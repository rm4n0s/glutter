package viewport3d

import (
	"encoding/binary"
	"log/slog"
	"math"
	"math/bits"
	"slices"

	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/vecmath"
)

// The retained items (SPEC §27.8, step 70.1). A scene of many items would cost the CPU its size at every frame: a matrix, a
// record and often a draw for each item. The opaque items of a scene that stays as it is for some frames are kept on the GPU
// instead: their matrices are relative to an anchor, a point near the eye, and the camera is one matrix of the frame's data, so a
// frame in which only the camera moved writes nothing for them. An item that changes writes its own record. The items that share
// a mesh are instances of it, and the small meshes that few items share are merged into one buffer, whose vertices name their
// item, so that thousands of them are one draw.
//
// Everything else (transparent, selected and PBR items, lines, points, the scenes of few items, and every item while there are
// edges, sections or shadows) is drawn item by item, as Renderer.Draw does.

const (
	// retainMin is how many items that could be retained make it worth while, and retainStill the frames in which no item came
	// or went before they are.
	retainMin   = 256
	retainStill = 3
	// retainChunk is how many items are culled together. They are near each other (mortonOf).
	retainChunk = 128
	// mergeVertices is the largest mesh that is merged, mergeShared the number of items that share a mesh from which it is drawn
	// with instances, mergeItems the fewest items of a merged mesh, and mergeTotal the most vertices of all.
	mergeVertices = 2048
	mergeShared   = 8
	mergeItems    = 16
	mergeTotal    = 1 << 21
	// edgeTotal is the most segments of the edges of the retained items.
	edgeTotal = 1 << 20
	// mergedStride is the size of the matrix of a merged item in its texture, and mergedRow the number of items in a row of it
	// (1024 texels, as mesh.wgsl reads it).
	mergedStride = 64
	mergedRow    = 256
	// maxDrift is how far the eye may be from the anchor, in pixels at the near plane: float32 numbers relative to the anchor are
	// then exact to a twentieth of a pixel.
	maxDrift = 2e5
)

// retainedSlot is the place of an item: its record in the instance buffer, or in the texture of the merged items.
type retainedSlot struct {
	item     *Item
	mesh     *Mesh
	material Material
	// seq and look are those of the item when the record was written.
	seq, look uint64
	group     int32
	chunk     int32
	// live is whether the item is drawn from here. The record of one that is not draws nothing.
	live bool
}

// retainedChunk is some slots of a group that are culled together.
type retainedChunk struct {
	first, end int32
	// firstIndex and endIndex are the indices of a merged mesh.
	firstIndex, endIndex int
	// firstSegment and endSegment are the edges of the items, when they are drawn.
	firstSegment, endSegment int
	box                      vecmath.Box3
	live                     int
	stale                    bool
}

// retainedGroup is what one pipeline, material and mesh draw.
type retainedGroup struct {
	// mesh is the mesh that the items share, nil for a merged one, whose buffers are the group's own.
	mesh     *Mesh
	material Material
	look     retainedLook
	version  uint64
	variant  uint8
	// off says that the material changed into one that is drawn in another way: the items are drawn one by one.
	off bool
	// pbr says that the material is a PBR one: its items are drawn into the float target (drawRetainedPBR).
	pbr                      bool
	firstChunk, endChunk     int
	pos, normals, ids, index *gpu.Buffer
}

// retainedLook is what a material decides about how its items are drawn.
type retainedLook struct{ doubleSided, transparent, texture, colors bool }

func lookOf(m Material) retainedLook {
	if pm, ok := m.(*PBRMaterial); ok {
		return retainedLook{doubleSided: pm.doubleSided, transparent: pm.alphaMode == AlphaModeBlend}
	}
	s := surfaceOf(m)
	return retainedLook{s.doubleSided, s.Transparent(), s.texture != nil, s.vertexColors}
}

// retained is what a renderer keeps of a scene.
type retained struct {
	// on says that this frame draws from it.
	on     bool
	slots  []retainedSlot
	groups []retainedGroup
	chunks []retainedChunk
	// merged is the first slot of the merged items; the ones before are instances.
	merged int
	live   int
	// gone is the number of slots whose item left the scene: they name none (nobody), so that nothing keeps it.
	gone   int
	nobody Item
	anchor vecmath.Vec3

	// seq and list are those of the scene when the slots were brought up to date, and still the frames since list changed.
	seq, list uint64
	still     int
	// loose are the items that are not drawn from here, and fresh the number of those that could be. stale says to find them again.
	loose []*Item
	fresh int
	stale bool
	// failed says that the GPU had no room: nothing is retained any more.
	failed bool

	// bytes are the records of the slots: the instances, then the matrices of the merged items from texBase on; lo and hi are the
	// slots that changed since they were written.
	bytes   []byte
	texBase int
	lo, hi  int
	inst    *gpu.Buffer
	tex     *gpu.Texture
	group   *gpu.BindGroup
	// texFirst is the first slot in the texture: the first merged one, or 0 when the items have edges, which read it too.
	texFirst int

	// edged says that the items are retained with their feature edges, angle the angle of those, and segments and edgeGroup what draws
	// them. tooMany is the number of the list of the scene (Scene.list) whose edges were too many.
	edged bool
	angle float64
	// shadowed says that the items cast shadows, so that no meshes are merged. pbr is the number of the groups of PBR materials.
	shadowed  bool
	pbr       int
	segments  *gpu.Buffer
	edgeGroup *gpu.BindGroup
	tooMany   uint64
}

// release frees the GPU resources and forgets the items.
func (t *retained) release() {
	for i := range t.groups {
		g := &t.groups[i]
		for _, b := range []*gpu.Buffer{g.pos, g.normals, g.ids, g.index} {
			if b != nil {
				b.Release()
			}
		}
	}
	for _, g := range []*gpu.BindGroup{t.group, t.edgeGroup} {
		if g != nil {
			g.Release()
		}
	}
	if t.segments != nil {
		t.segments.Release()
	}
	if t.tex != nil {
		t.tex.Release()
	}
	if t.inst != nil {
		t.inst.Release()
	}
	*t = retained{loose: t.loose[:0], bytes: t.bytes, failed: t.failed, stale: true, list: t.list, still: t.still, tooMany: t.tooMany}
	clear(t.loose[:cap(t.loose)])
}

// retainable says whether an item can be drawn from the retained ones.
func (r *Renderer) retainable(it *Item) bool {
	if !it.visible || it.selected || it.layers&r.layers == 0 || it.mesh.data.Primitive != PrimitiveTriangles || it.skin != nil || it.mesh.local.IsEmpty() {
		return false
	}
	if len(it.morphWeights) != 0 {
		return false
	}
	if pm, ok := it.material.(*PBRMaterial); ok {
		return pm.alphaMode != AlphaModeBlend
	}
	s := surfaceOf(it.material)
	return s != nil && !s.Transparent()
}

// retain brings the retained items up to date with the scene, and returns the items that the frame draws one by one.
func (r *Renderer) retain(cam *Camera, eye vecmath.Vec3, height float64, edged, shadowed bool, angle float64) []*Item {
	s, t := r.scene, &r.ret
	t.on = false
	if t.failed || edged && t.tooMany == s.list || len(t.slots) == 0 && len(s.items) < retainMin {
		return s.items
	}
	if t.list != s.list {
		t.list, t.still, t.stale = s.list, 0, true
	} else if t.still < retainStill {
		t.still++
	}
	if len(t.slots) > 0 && (t.edged != edged || t.shadowed != shadowed || edged && t.angle != angle) {
		t.release() // the display mode changed: they are made again below
	}
	for i := range t.groups {
		g := &t.groups[i]
		if v := g.material.core().version; v != g.version {
			g.version = v
			if off := lookOf(g.material) != g.look; off != g.off {
				g.off = off
				r.groupChanged(g)
			}
		}
	}
	if t.seq != s.seq {
		t.seq = s.seq
		for i := range t.slots {
			sl := &t.slots[i]
			switch it := sl.item; {
			case sl.seq == it.seq:
			case sl.look == it.look: // it only moved
				sl.seq = it.seq
				if sl.live {
					t.place(i)
					t.chunks[sl.chunk].stale = true
					t.lo, t.hi = min(t.lo, i), max(t.hi, i+1)
				}
			default:
				r.slotChanged(i, sl)
			}
		}
	}
	if t.stale {
		r.findLoose()
	}
	switch {
	case t.gone > 0 && t.gone == len(t.slots):
		t.release()
		r.findLoose()
	case t.still >= retainStill && (t.fresh >= max(retainMin, t.live/4) || t.gone > max(retainMin, t.live)):
		r.buildRetained(eye, edged, shadowed, angle)
		r.findLoose()
	}
	if t.live == 0 {
		return s.items
	}
	if eye.Sub(t.anchor).Length()*pixelsPerUnit(cam, height) > maxDrift {
		t.anchor = eye
		for i := range t.slots {
			t.place(i)
		}
		t.lo, t.hi = 0, len(t.slots)
	}
	for i := range t.chunks {
		if c := &t.chunks[i]; c.stale {
			t.measure(c)
		}
	}
	t.on = t.upload(r)
	if !t.on {
		return s.items
	}
	return t.loose
}

// pixelsPerUnit is the size of a unit of the world at the near plane, in pixels.
func pixelsPerUnit(cam *Camera, height float64) float64 {
	near := cam.Distance()
	if cam.Kind() == ProjectionKindPerspective {
		near = cam.Near()
	}
	return height / 2 / (math.Tan(cam.FieldOfView()/2) * near)
}

// slotChanged is told that the item of a slot changed.
func (r *Renderer) slotChanged(i int, sl *retainedSlot) {
	t, it := &r.ret, sl.item
	sl.seq, sl.look = it.seq, it.look
	live := it.scene == r.scene && it.mesh == sl.mesh && it.material == sl.material && !t.groups[sl.group].off && r.retainable(it)
	if live != sl.live {
		sl.live, t.stale = live, true
		if live {
			t.live++
		} else {
			t.live--
		}
	}
	t.place(i)
	t.chunks[sl.chunk].stale = true
	t.lo, t.hi = min(t.lo, i), max(t.hi, i+1)
	if it.scene != r.scene && it != &t.nobody {
		*sl = retainedSlot{item: &t.nobody, group: sl.group, chunk: sl.chunk}
		t.gone++
	}
}

// groupChanged looks at the items of a group again.
func (r *Renderer) groupChanged(g *retainedGroup) {
	for c := g.firstChunk; c < g.endChunk; c++ {
		for i := r.ret.chunks[c].first; i < r.ret.chunks[c].end; i++ {
			r.slotChanged(int(i), &r.ret.slots[i])
		}
	}
}

// findLoose finds the items that the retained ones leave out.
func (r *Renderer) findLoose() {
	s, t := r.scene, &r.ret
	t.stale, t.fresh = false, 0
	s.marks++
	for i := range t.slots {
		if t.slots[i].live {
			t.slots[i].item.mark = s.marks
		}
	}
	clear(t.loose)
	t.loose = t.loose[:0]
	for _, it := range s.items {
		if it.mark != s.marks {
			t.loose = append(t.loose, it)
			if r.retainable(it) {
				t.fresh++
			}
		}
	}
}

// place writes the record of a slot: the item's matrix relative to the anchor.
func (t *retained) place(i int) {
	if i < t.merged {
		t.placeAt(i, i*instanceStride)
	}
	if i >= t.texFirst {
		t.placeAt(i, t.texBase+(i-t.texFirst)*mergedStride)
	}
}

// placeAt writes the matrix of a slot at an offset of the records.
func (t *retained) placeAt(i, off int) {
	sl := &t.slots[i]
	if !sl.live {
		m := [16]float32{15: 1} // every vertex at one point: nothing is drawn
		putMat(t.bytes, off, &m)
		return
	}
	// The anchor is taken off in float64. The last row is 0, 0, 0, 1 for all but a degenerate item. (Written out, and not through an
	// array: a scene in which everything moves does this for every item at every frame.)
	w, b, a := &sl.item.placed().model, t.bytes[off:off+64:off+64], &t.anchor
	k0, k1, k2, k3 := w[3], w[7], w[11], w[15]
	binary.LittleEndian.PutUint32(b[0:], math.Float32bits(float32(w[0]-a.X*k0)))
	binary.LittleEndian.PutUint32(b[4:], math.Float32bits(float32(w[1]-a.Y*k0)))
	binary.LittleEndian.PutUint32(b[8:], math.Float32bits(float32(w[2]-a.Z*k0)))
	binary.LittleEndian.PutUint32(b[12:], math.Float32bits(float32(k0)))
	binary.LittleEndian.PutUint32(b[16:], math.Float32bits(float32(w[4]-a.X*k1)))
	binary.LittleEndian.PutUint32(b[20:], math.Float32bits(float32(w[5]-a.Y*k1)))
	binary.LittleEndian.PutUint32(b[24:], math.Float32bits(float32(w[6]-a.Z*k1)))
	binary.LittleEndian.PutUint32(b[28:], math.Float32bits(float32(k1)))
	binary.LittleEndian.PutUint32(b[32:], math.Float32bits(float32(w[8]-a.X*k2)))
	binary.LittleEndian.PutUint32(b[36:], math.Float32bits(float32(w[9]-a.Y*k2)))
	binary.LittleEndian.PutUint32(b[40:], math.Float32bits(float32(w[10]-a.Z*k2)))
	binary.LittleEndian.PutUint32(b[44:], math.Float32bits(float32(k2)))
	binary.LittleEndian.PutUint32(b[48:], math.Float32bits(float32(w[12]-a.X*k3)))
	binary.LittleEndian.PutUint32(b[52:], math.Float32bits(float32(w[13]-a.Y*k3)))
	binary.LittleEndian.PutUint32(b[56:], math.Float32bits(float32(w[14]-a.Z*k3)))
	binary.LittleEndian.PutUint32(b[60:], math.Float32bits(float32(k3)))
}

// measure makes the box of a chunk.
func (t *retained) measure(c *retainedChunk) {
	c.stale, c.live = false, 0
	lo, hi := vecmath.Vec3{X: math.Inf(1), Y: math.Inf(1), Z: math.Inf(1)}, vecmath.Vec3{X: math.Inf(-1), Y: math.Inf(-1), Z: math.Inf(-1)}
	for i := c.first; i < c.end; i++ {
		if !t.slots[i].live {
			continue
		}
		c.live++
		s := &t.slots[i].item.sphere
		// (Comparisons, because min and max of float64 numbers are calls on wasm.)
		if v := s.Center.X - s.Radius; v < lo.X {
			lo.X = v
		}
		if v := s.Center.Y - s.Radius; v < lo.Y {
			lo.Y = v
		}
		if v := s.Center.Z - s.Radius; v < lo.Z {
			lo.Z = v
		}
		if v := s.Center.X + s.Radius; v > hi.X {
			hi.X = v
		}
		if v := s.Center.Y + s.Radius; v > hi.Y {
			hi.Y = v
		}
		if v := s.Center.Z + s.Radius; v > hi.Z {
			hi.Z = v
		}
	}
	c.box = vecmath.Box3{Min: lo, Max: hi}
}

// upload writes the records that changed.
func (t *retained) upload(r *Renderer) bool {
	if t.lo >= t.hi {
		return true
	}
	q := r.dev.Queue()
	if lo, hi := t.lo, min(t.hi, t.merged); lo < hi {
		q.WriteBuffer(t.inst, lo*instanceStride, t.bytes[lo*instanceStride:hi*instanceStride])
	}
	if lo, hi := max(t.lo, t.texFirst)-t.texFirst, t.hi-t.texFirst; lo < hi {
		first, end := lo/mergedRow, (hi+mergedRow-1)/mergedRow
		const row = mergedRow * mergedStride
		q.WriteTexture(gpu.TextureCopy{Texture: t.tex, Origin: gpu.Origin3D{Y: first}}, t.bytes[t.texBase+first*row:t.texBase+end*row],
			gpu.DataLayout{BytesPerRow: row}, gpu.Extent3D{Width: 1024, Height: end - first, DepthOrArrayLayers: 1})
	}
	t.lo, t.hi = len(t.slots), 0
	return true
}

// mortonOf numbers a point of the box so that points near each other have numbers near each other.
func mortonOf(p vecmath.Vec3, b vecmath.Box3) uint64 {
	size := b.Size()
	cell := func(v, lo, size float64) uint64 {
		if size <= 0 {
			return 0
		}
		x := uint64(min(max((v-lo)/size, 0), 1) * 1023)
		x = (x | x<<16) & 0x030000FF
		x = (x | x<<8) & 0x0300F00F
		x = (x | x<<4) & 0x030C30C3
		return (x | x<<2) & 0x09249249
	}
	return cell(p.X, b.Min.X, size.X) | cell(p.Y, b.Min.Y, size.Y)<<1 | cell(p.Z, b.Min.Z, size.Z)<<2
}

// buildRetained makes the retained items of the scene as it is.
func (r *Renderer) buildRetained(eye vecmath.Vec3, edged, shadowed bool, angle float64) {
	s, t := r.scene, &r.ret
	t.release()
	t.edged, t.shadowed, t.angle = edged, shadowed, angle
	t.anchor, t.seq, t.list, t.still = eye, s.seq, s.list, retainStill
	type shared struct {
		material Material
		mesh     *Mesh
	}
	type mergedKey struct {
		material Material
		normals  bool
	}
	uses := map[shared]int{}
	for _, it := range s.items {
		if r.retainable(it) {
			uses[shared{it.material, it.mesh}]++
		}
	}
	// The meshes to merge: small ones that few items share, whose material reads no texture coordinates and no colors.
	mergeable := func(it *Item) bool {
		d, m := &it.mesh.data, surfaceOf(it.material)
		return m != nil && !shadowed && uses[shared{it.material, it.mesh}] < mergeShared && len(d.Positions)/3 <= mergeVertices && it.mesh.IndexCount() <= 6*mergeVertices &&
			(m.texture == nil || len(d.TexCoords) == 0) && (!m.vertexColors || len(d.Colors) == 0)
	}
	merges, vertices := map[mergedKey]int{}, 0
	for _, it := range s.items {
		if r.retainable(it) && mergeable(it) {
			merges[mergedKey{it.material, len(it.mesh.data.Normals) != 0}]++
			vertices += len(it.mesh.data.Positions) / 3
		}
	}
	if vertices > mergeTotal {
		clear(merges)
	}
	// The groups, the merged ones after the others, and the items in their order, those near each other together.
	type entry struct {
		key  uint64
		item *Item
	}
	groupOf := map[any]int{}
	var merged []retainedGroup
	var entries []entry
	bounds := s.Bounds()
	for _, it := range s.items {
		if !r.retainable(it) {
			continue
		}
		look, version := lookOf(it.material), it.material.core().version
		mk := mergedKey{it.material, len(it.mesh.data.Normals) != 0}
		key := mortonOf(it.sphere.Center, bounds)
		if merges[mk] >= mergeItems && mergeable(it) {
			g, ok := groupOf[mk]
			if !ok {
				g = len(merged)
				groupOf[mk] = g
				grp := retainedGroup{material: it.material, look: look, version: version}
				if mk.normals {
					grp.variant = 1
				}
				merged = append(merged, grp)
			}
			key |= 1<<63 | uint64(g)<<32
		} else {
			sk := shared{it.material, it.mesh}
			g, ok := groupOf[sk]
			if !ok {
				g = len(t.groups)
				groupOf[sk] = g
				_, pbr := it.material.(*PBRMaterial)
				if pbr {
					t.pbr++
				}
				t.groups = append(t.groups, retainedGroup{mesh: it.mesh, material: it.material, look: look, version: version, pbr: pbr})
			}
			key |= uint64(g) << 32
		}
		entries = append(entries, entry{key, it})
	}
	slices.SortStableFunc(entries, func(a, b entry) int {
		switch {
		case a.key < b.key:
			return -1
		case a.key > b.key:
			return 1
		}
		return 0
	})
	firstMerged := len(t.groups)
	t.groups = append(t.groups, merged...)
	t.slots = make([]retainedSlot, len(entries))
	t.merged = len(entries)
	last := -1
	for i, e := range entries {
		g := int(e.key >> 32 & 0x7FFFFFFF)
		if e.key>>63 != 0 {
			g += firstMerged
			t.merged = min(t.merged, i)
		}
		if g != last || i-int(t.chunks[len(t.chunks)-1].first) == retainChunk {
			if g != last {
				t.groups[g].firstChunk = len(t.chunks)
			}
			last = g
			t.chunks = append(t.chunks, retainedChunk{first: int32(i), stale: true})
		}
		c := len(t.chunks) - 1
		t.chunks[c].end, t.groups[g].endChunk = int32(i+1), c+1
		t.slots[i] = retainedSlot{item: e.item, mesh: e.item.mesh, material: e.item.material, seq: e.item.seq, look: e.item.look, group: int32(g), chunk: int32(c), live: true}
	}
	t.live = len(t.slots)
	t.texBase = t.merged * instanceStride
	if t.texFirst = t.merged; edged {
		t.texFirst = 0
	}
	rows := (len(t.slots) - t.texFirst + mergedRow - 1) / mergedRow
	t.bytes = make([]byte, t.texBase+rows*mergedRow*mergedStride)
	for i := range t.slots {
		t.place(i)
	}
	for i := 0; i < t.merged; i++ {
		if g := &t.groups[t.slots[i].group]; g.pbr {
			// The PBR shader reads what the mesh has from the record.
			if m := r.meshState(g.mesh); m.pos != nil && r.ensureFull(m, g.mesh) {
				putVec4(t.bytes, i*instanceStride+80, 0, 0, 0, float32(m.flags))
			}
		}
	}
	t.lo, t.hi = 0, len(t.slots)
	if err := r.makeRetained(firstMerged, rows); err != nil {
		slog.Error("viewport3d: the items could not be kept on the GPU", "err", err)
		t.failed = true
		t.release()
	}
	if edged && t.tooMany == s.list {
		t.release()
	}
}

// makeRetained makes the buffers of the retained items, and the merged meshes.
func (r *Renderer) makeRetained(firstMerged, rows int) error {
	t := &r.ret
	var err error
	if t.merged > 0 {
		if t.inst, err = r.dev.NewBuffer(gpu.BufferDesc{Label: "viewport3d retained items", Size: t.merged * instanceStride, Usage: gpu.BufferUsageVertex | gpu.BufferUsageCopyDst}); err != nil {
			return err
		}
	}
	if rows == 0 {
		return nil
	}
	if t.tex, err = r.dev.NewTexture(gpu.TextureDesc{Label: "viewport3d merged items", Size: gpu.Extent3D{Width: 1024, Height: rows, DepthOrArrayLayers: 1},
		Format: gpu.TextureFormatRGBA32Float, Usage: gpu.TextureUsageTextureBinding}); err != nil {
		return err
	}
	for i := firstMerged; i < len(t.groups); i++ {
		if err := r.mergeMeshes(&t.groups[i]); err != nil {
			return err
		}
	}
	if t.edged {
		return r.mergeEdges()
	}
	return nil
}

// mergeMeshes makes the buffers of a merged group: the vertices of its items one after the other, with the number of their item.
func (r *Renderer) mergeMeshes(g *retainedGroup) error {
	t := &r.ret
	vertices, indices := 0, 0
	for c := g.firstChunk; c < g.endChunk; c++ {
		for i := t.chunks[c].first; i < t.chunks[c].end; i++ {
			vertices += t.slots[i].mesh.VertexCount()
			indices += t.slots[i].mesh.IndexCount()
		}
	}
	pos, normals := make([]float32, 0, 3*vertices), make([]float32, 0, 3*vertices)
	ids, index := make([]byte, 0, 4*vertices), make([]byte, 0, 4*indices)
	base := 0
	for c := g.firstChunk; c < g.endChunk; c++ {
		ch := &t.chunks[c]
		ch.firstIndex = len(index) / 4
		for i := ch.first; i < ch.end; i++ {
			m := t.slots[i].mesh
			pos = append(pos, m.data.Positions...)
			normals = append(normals, m.data.Normals...)
			n := m.VertexCount()
			for v := 0; v < n; v++ {
				ids = binary.LittleEndian.AppendUint32(ids, uint32(int(i)-t.texFirst))
			}
			for k := 0; k < m.IndexCount(); k++ {
				index = binary.LittleEndian.AppendUint32(index, uint32(base+m.index(k)))
			}
			base += n
		}
		ch.endIndex = len(index) / 4
	}
	var err error
	if g.pos, err = r.newBuffer("viewport3d merged positions", floatBytes(nil, pos), gpu.BufferUsageVertex); err != nil {
		return err
	}
	if g.variant&1 != 0 {
		if g.normals, err = r.newBuffer("viewport3d merged normals", floatBytes(nil, normals), gpu.BufferUsageVertex); err != nil {
			return err
		}
	}
	if g.ids, err = r.newBuffer("viewport3d merged item numbers", ids, gpu.BufferUsageVertex); err != nil {
		return err
	}
	g.index, err = r.newBuffer("viewport3d merged indices", index, gpu.BufferUsageIndex)
	return err
}

// mergeEdges makes the buffer of the feature edges of the items, in the order of their slots.
func (r *Renderer) mergeEdges() error {
	t := &r.ret
	var all []float32
	for c := range t.chunks {
		ch := &t.chunks[c]
		ch.firstSegment = len(all) / segmentFloats
		for i := ch.first; i < ch.end; i++ {
			em, err := FeatureEdges(t.slots[i].mesh, t.angle)
			if err != nil {
				return err
			}
			r.segs = em.segments(r.segs)
			n := len(all)
			all = append(all, r.segs...)
			for k := n + segmentFloats - 1; k < len(all); k += segmentFloats {
				all[k] = math.Float32frombits(uint32(i)) // the number of the item, in place of that of the segment
			}
		}
		ch.endSegment = len(all) / segmentFloats
		if ch.endSegment > edgeTotal {
			t.tooMany = r.scene.list
			return nil
		}
	}
	var err error
	t.segments, err = r.newBuffer("viewport3d retained edges", floatBytes(nil, all), gpu.BufferUsageVertex)
	return err
}

// drawRetainedEdges draws the edges of the retained items that are in view.
func (r *Renderer) drawRetainedEdges(pass *gpu.RenderPass, base pipeKey, linePipe *gpu.RenderPipeline, frustum *vecmath.Frustum) {
	t := &r.ret
	pk := base
	pk.kind = pipeMergedEdges
	pipe := r.pipeline(pk)
	if pipe == nil || linePipe == nil {
		return
	}
	mat := r.materialState(r.edges, linePipe)
	if mat.group == nil {
		return
	}
	if t.edgeGroup == nil {
		var err error
		if t.edgeGroup, err = r.dev.NewBindGroup(gpu.BindGroupDesc{Label: "viewport3d retained edges", Layout: pipe.BindGroupLayout(2),
			Entries: []gpu.BindGroupEntry{{Binding: 0, TextureView: t.tex.View()}}}); err != nil {
			slog.Error("viewport3d: the edges could not be drawn", "err", err)
			t.failed = true
			return
		}
	}
	pass.SetPipeline(pipe)
	pass.SetBindGroup(1, mat.group, 0)
	pass.SetBindGroup(2, t.edgeGroup)
	pass.SetVertexBuffer(1, r.corners, 0)
	for c := 0; c < len(t.chunks); {
		first := c
		for c < len(t.chunks) && t.chunks[c].live > 0 && frustum.IntersectsBox(t.chunks[c].box) {
			c++
		}
		if c == first {
			c++
			continue
		}
		if a, b := t.chunks[first].firstSegment, t.chunks[c-1].endSegment; a < b {
			pass.SetVertexBuffer(0, t.segments, a*segmentFloats*4)
			pass.Draw(6, b-a, 0, 0)
			r.stats.Draws++
			r.stats.EdgeDraws++
		}
	}
}

// drawRetained draws the retained items that are in view.
func (r *Renderer) drawRetained(pass *gpu.RenderPass, base pipeKey, basePipe *gpu.RenderPipeline, frustum *vecmath.Frustum) {
	t := &r.ret
	for gi := range t.groups {
		g := &t.groups[gi]
		if g.off || g.pbr {
			continue
		}
		pk := base
		pk.noCull = g.look.doubleSided
		var mesh *meshGPU
		if g.mesh != nil {
			if mesh = r.meshState(g.mesh); mesh.pos == nil {
				continue
			}
			pk.kind, pk.variant = pipeTriangles, mesh.variant
		} else {
			pk.kind, pk.variant = pipeMerged, g.variant
		}
		pipe, mat := r.pipeline(pk), r.materialState(g.material, basePipe)
		if pipe == nil || mat.group == nil {
			continue
		}
		bound := false
		for c := g.firstChunk; c < g.endChunk; {
			first := c
			for ; c < g.endChunk && t.chunks[c].live > 0 && frustum.IntersectsBox(t.chunks[c].box); c++ {
				r.stats.Items += t.chunks[c].live
				r.stats.Instances += t.chunks[c].live
			}
			if c == first {
				r.stats.Culled += t.chunks[c].live
				c++
				continue
			}
			if !bound {
				bound = true
				pass.SetPipeline(pipe)
				pass.SetBindGroup(1, mat.group, 0)
				if mesh != nil {
					r.bindMesh(pass, mesh)
				} else if !r.bindMerged(pass, pipe, g) {
					return
				}
			}
			a, b := &t.chunks[first], &t.chunks[c-1]
			if mesh == nil {
				pass.DrawIndexed(b.endIndex-a.firstIndex, 1, a.firstIndex, 0, 0)
			} else {
				pass.SetVertexBuffer(1+bits.OnesCount8(mesh.variant), t.inst, int(a.first)*instanceStride)
				if mesh.index != nil {
					pass.DrawIndexed(mesh.count, int(b.end-a.first), 0, 0, 0)
				} else {
					pass.Draw(mesh.count, int(b.end-a.first), 0, 0)
				}
			}
			r.stats.Draws++
			r.stats.Batches++
		}
	}
}

// bindMerged binds the buffers of a merged mesh, and the texture with the matrices of its items.
func (r *Renderer) bindMerged(pass *gpu.RenderPass, pipe *gpu.RenderPipeline, g *retainedGroup) bool {
	t := &r.ret
	if t.group == nil {
		var err error
		if t.group, err = r.dev.NewBindGroup(gpu.BindGroupDesc{Label: "viewport3d merged items", Layout: pipe.BindGroupLayout(2),
			Entries: []gpu.BindGroupEntry{{Binding: 0, TextureView: t.tex.View()}}}); err != nil {
			slog.Error("viewport3d: the merged items could not be drawn", "err", err)
			t.failed = true
			return false
		}
	}
	pass.SetBindGroup(2, t.group)
	pass.SetVertexBuffer(0, g.pos, 0)
	slot := 1
	if g.normals != nil {
		pass.SetVertexBuffer(slot, g.normals, 0)
		slot++
	}
	pass.SetVertexBuffer(slot, g.ids, 0)
	pass.SetIndexBuffer32(g.index, 0)
	return true
}

// runs calls draw for each run of chunks of a group that are in view: the first slot and the number of slots.
func (r *Renderer) runs(g *retainedGroup, frustum *vecmath.Frustum, draw func(first, count int)) {
	t := &r.ret
	for c := g.firstChunk; c < g.endChunk; {
		first := c
		for ; c < g.endChunk && t.chunks[c].live > 0 && frustum.IntersectsBox(t.chunks[c].box); c++ {
			r.stats.Items += t.chunks[c].live
			r.stats.Instances += t.chunks[c].live
		}
		if c == first {
			r.stats.Culled += t.chunks[c].live
			c++
			continue
		}
		draw(int(t.chunks[first].first), int(t.chunks[c-1].end-t.chunks[first].first))
		r.stats.Draws++
		r.stats.Batches++
	}
}

// drawRetainedPBR draws the retained items of PBR materials, in the pass of the float target. pipe gives the layouts of the groups.
func (r *Renderer) drawRetainedPBR(pass *gpu.RenderPass, dc *drawCtx, pipe *gpu.RenderPipeline, frustum *vecmath.Frustum) {
	t := &r.ret
	if !t.on || t.pbr == 0 {
		return
	}
	pass.SetBindGroup(0, r.frameGroup, retainedFrame)
	for gi := range t.groups {
		g := &t.groups[gi]
		if g.off || !g.pbr {
			continue
		}
		mesh := r.meshState(g.mesh)
		if mesh.pos == nil || !r.ensureFull(mesh, g.mesh) {
			continue
		}
		pk := dc.pbrKey
		pk.noCull = g.look.doubleSided
		if r.pbr.hdr.one {
			pk.samples = 1
		}
		pl, mat, morph := r.pipeline(pk), r.materialState(g.material, pipe), r.morphGroup(mesh, pipe, false)
		if pl == nil || mat.group == nil || morph == nil {
			continue
		}
		pass.SetPipeline(pl)
		pass.SetBindGroup(1, mat.group, 0)
		pass.SetBindGroup(3, morph)
		pass.SetVertexBuffer(0, mesh.full, 0)
		r.setIndices(pass, mesh)
		r.runs(g, frustum, func(first, count int) {
			pass.SetVertexBuffer(1, t.inst, first*instanceStride)
			r.drawCopies(pass, mesh, count)
		})
	}
	pass.SetBindGroup(0, r.frameGroup, 0)
}

// drawCopies draws instances of the mesh that is bound.
func (r *Renderer) drawCopies(pass *gpu.RenderPass, mesh *meshGPU, count int) {
	if mesh.index != nil {
		pass.DrawIndexed(mesh.count, count, 0, 0, 0)
	} else {
		pass.Draw(mesh.count, count, 0, 0)
	}
}

// drawRetainedShadows draws the retained items into the shadow map, with the pipeline of the simple casters.
func (r *Renderer) drawRetainedShadows(pass *gpu.RenderPass) {
	t := &r.ret
	if !t.on {
		return
	}
	pass.SetBindGroup(0, r.pbr.shadow.viewGroup, uniformAlign)
	for gi := range t.groups {
		g := &t.groups[gi]
		if g.off || g.mesh == nil {
			continue
		}
		mesh := r.meshState(g.mesh)
		if mesh.pos == nil {
			continue
		}
		first := int(t.chunks[g.firstChunk].first)
		pass.SetVertexBuffer(0, mesh.pos, 0)
		r.setIndices(pass, mesh)
		pass.SetVertexBuffer(1, t.inst, first*instanceStride)
		r.drawCopies(pass, mesh, int(t.chunks[g.endChunk-1].end)-first)
	}
}

// shadowViews makes the matrices that take the casters to the clip space of the light: the identity, and the light's for the retained
// items.
func (r *Renderer) shadowViews(simple *gpu.RenderPipeline) bool {
	s := &r.pbr.shadow
	var err error
	if s.viewBuf == nil {
		if s.viewBuf, err = r.dev.NewBuffer(gpu.BufferDesc{Label: "viewport3d shadow views", Size: 2 * uniformAlign, Usage: gpu.BufferUsageUniform | gpu.BufferUsageCopyDst}); err != nil {
			slog.Error("viewport3d: the shadow could not be made", "err", err)
			return false
		}
	}
	if s.viewGroup == nil {
		if s.viewGroup, err = r.dev.NewBindGroup(gpu.BindGroupDesc{Label: "viewport3d shadow views", Layout: simple.BindGroupLayout(0),
			Entries: []gpu.BindGroupEntry{{Binding: 2, Buffer: s.viewBuf, Size: 64}}}); err != nil {
			slog.Error("viewport3d: the shadow could not be made", "err", err)
			return false
		}
	}
	ident, light := vecmath.Mat4Identity().Float32(), r.pbr.light.lightWorld.Mul(vecmath.NewMat4Translation(r.ret.anchor)).Float32()
	putMat(s.viewBytes[:], 0, &ident)
	putMat(s.viewBytes[:], uniformAlign, &light)
	r.dev.Queue().WriteBuffer(s.viewBuf, 0, s.viewBytes[:])
	return true
}
