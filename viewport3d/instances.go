package viewport3d

import (
	"encoding/binary"
	"log/slog"
	"math"
	"math/bits"
	"slices"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
)

// matrixStride is the size of the matrix of an instance of Instances: its columns in float32.
const matrixStride = 64

// Instances draws many copies of one mesh with one material: particles, a crowd, a forest, the parts of an assembly that all move
// (SPEC §27.8). It is for the copies that change at every frame: SetPosition writes three numbers into what the GPU gets, where
// Item.SetTransform keeps a transform, a box and listeners for each item. Put it in a scene with Scene.AddInstances.
//
// The copies are drawn together: they have no names for picking and cannot be selected, have no edges and no caps, cast no shadow,
// and are culled all at once. The material is an UnlitMaterial or a PhongMaterial; a transparent one is drawn after the scene's
// transparent items, with the copies in their order. An Instances is used on the UI thread.
//
// Flutter: no counterpart
type Instances struct {
	scene    *Scene
	mesh     *Mesh
	material Material
	origin   vecmath.Vec3
	count    int
	visible  bool
	layers   uint32

	// data are the matrices, relative to origin (with the mesh's own origin in them), and colors the colors, as the GPU reads them.
	data   []byte
	colors []byte
	// shift is the mesh's origin, and scale the largest scale that a copy had.
	shift vecmath.Vec3
	scale float64

	// version counts the changes, lo and hi are the copies that changed since base, and colorVersion counts the changes of colors.
	version, base uint64
	lo, hi        int
	colorVersion  uint64
	// told says that the scene was told of a change that no frame has drawn.
	told bool

	// fixed is the box of the options, and box the one made of the positions when it is asked for.
	fixed    foundation.Opt[vecmath.Box3]
	box      vecmath.Box3
	boxStale bool
}

// InstancesOpts are the optional parameters of NewInstances.
//
// Flutter: no counterpart
type InstancesOpts struct {
	// Origin is the point that the copies are kept relative to, in float32: give one near them when they are far from the origin of
	// the world (they are exact to a millimeter up to 8 km from it).
	Origin vecmath.Vec3
	// Bounds is a box of the world that holds every copy wherever it goes. Without it the box is made of the positions, at each frame
	// in which some changed.
	Bounds foundation.Opt[vecmath.Box3]
	// Hidden makes the copies invisible.
	Hidden bool
	// Layers is a bit mask of the layers the copies are in; the default (0) is all of them.
	Layers uint32
}

// TagInstancesInvalid is the tag of the panic, in debug builds, of NewInstances for a mesh or a material that it cannot draw or a
// negative count, and of the setters of Instances for a copy that is not there.
//
// Flutter: no counterpart
const TagInstancesInvalid = "InstancesInvalid"

// NewInstances makes count copies of the mesh of triangles, all at the origin.
//
// Flutter: no counterpart
func NewInstances(mesh *Mesh, material Material, count int, opts ...InstancesOpts) *Instances {
	o := firstOpts(opts)
	if foundation.DebugMode && (mesh == nil || mesh.Primitive() != PrimitiveTriangles || surfaceOf(material) == nil || count < 0) {
		panic(errors.New(TagInstancesInvalid, "instances have a mesh of triangles, a Phong or an unlit material, and a count that is not negative", "count", count))
	}
	in := &Instances{mesh: mesh, material: material, origin: o.Origin, count: count, visible: !o.Hidden, layers: o.Layers, fixed: o.Bounds,
		data: make([]byte, count*matrixStride), colors: make([]byte, count*4), shift: mesh.data.Origin, scale: 1, boxStale: true, version: 1}
	if in.layers == 0 {
		in.layers = AllLayers
	}
	for i := 0; i < count; i++ {
		in.write(i, vecmath.Mat4Identity())
	}
	return in
}

// Mesh is the mesh of the copies.
//
// Flutter: no counterpart
func (in *Instances) Mesh() *Mesh { return in.mesh }

// Material is the material of the copies.
//
// Flutter: no counterpart
func (in *Instances) Material() Material { return in.material }

// Capacity is the count that NewInstances was given.
//
// Flutter: no counterpart
func (in *Instances) Capacity() int { return len(in.colors) / 4 }

// Count is how many copies are drawn: the first ones.
//
// Flutter: no counterpart
func (in *Instances) Count() int { return in.count }

// SetCount changes how many copies are drawn, up to Capacity: particles that come and go need no new Instances.
//
// Flutter: no counterpart
func (in *Instances) SetCount(n int) {
	if n = min(max(n, 0), in.Capacity()); n != in.count {
		in.count = n
		in.changed()
	}
}

// Visible says whether the copies are drawn.
//
// Flutter: no counterpart
func (in *Instances) Visible() bool { return in.visible }

// SetVisible shows or hides the copies.
//
// Flutter: no counterpart
func (in *Instances) SetVisible(v bool) {
	if in.visible != v {
		in.visible = v
		in.changed()
	}
}

// SetPosition moves the copy i to a point of the world and leaves its turn and its scale. SetPositions moves many in one call.
//
// Flutter: no counterpart
func (in *Instances) SetPosition(i int, p vecmath.Vec3) {
	in.check(i)
	if in.shift != (vecmath.Vec3{}) {
		in.place(i, p)
	} else {
		// The common case without a call: a call for each of many copies costs more than the move in WebAssembly (step 73.5).
		b := in.data[i*matrixStride+48 : i*matrixStride+60 : i*matrixStride+60]
		o := in.origin
		binary.LittleEndian.PutUint32(b[0:], math.Float32bits(float32(p.X-o.X)))
		binary.LittleEndian.PutUint32(b[4:], math.Float32bits(float32(p.Y-o.Y)))
		binary.LittleEndian.PutUint32(b[8:], math.Float32bits(float32(p.Z-o.Z)))
	}
	if i < in.lo || i >= in.hi {
		in.widen(i, i+1)
	}
	in.version++
	if !in.told || !in.boxStale {
		in.changed()
	}
}

// SetPositions moves the copies from first on to the points of the world of positions, one for each, and leaves their turns and
// their scales: the fastest way to move many, with one call for all of them (step 73.5: in WebAssembly a call for each of 10,000
// copies cost more than the moves). The copies are first to first+len(positions)-1, all of the capacity.
//
// Flutter: no counterpart
func (in *Instances) SetPositions(first int, positions []vecmath.Vec3) {
	if len(positions) == 0 {
		return
	}
	in.check(first)
	in.check(first + len(positions) - 1)
	if in.shift == (vecmath.Vec3{}) {
		o := in.origin
		data := in.data[first*matrixStride : (first+len(positions))*matrixStride]
		for k, p := range positions {
			b := data[k*matrixStride+48 : k*matrixStride+60 : k*matrixStride+60]
			binary.LittleEndian.PutUint32(b[0:], math.Float32bits(float32(p.X-o.X)))
			binary.LittleEndian.PutUint32(b[4:], math.Float32bits(float32(p.Y-o.Y)))
			binary.LittleEndian.PutUint32(b[8:], math.Float32bits(float32(p.Z-o.Z)))
		}
	} else {
		for k, p := range positions {
			in.place(first+k, p)
		}
	}
	in.touchedRange(first, first+len(positions))
}

// place writes the position of the copy i into its matrix.
func (in *Instances) place(i int, p vecmath.Vec3) {
	b := in.data[i*matrixStride : i*matrixStride+matrixStride : i*matrixStride+matrixStride]
	x, y, z := p.X-in.origin.X, p.Y-in.origin.Y, p.Z-in.origin.Z
	if in.shift != (vecmath.Vec3{}) {
		// The mesh's own origin, turned and scaled as the copy is.
		at := func(k int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[4*k:]))) }
		s := in.shift
		x += at(0)*s.X + at(4)*s.Y + at(8)*s.Z
		y += at(1)*s.X + at(5)*s.Y + at(9)*s.Z
		z += at(2)*s.X + at(6)*s.Y + at(10)*s.Z
	}
	binary.LittleEndian.PutUint32(b[48:], math.Float32bits(float32(x)))
	binary.LittleEndian.PutUint32(b[52:], math.Float32bits(float32(y)))
	binary.LittleEndian.PutUint32(b[56:], math.Float32bits(float32(z)))
}

// SetTransform gives the copy i a transform in the world.
//
// Flutter: no counterpart
func (in *Instances) SetTransform(i int, m vecmath.Mat4) {
	in.check(i)
	in.write(i, m)
	in.touched(i)
}

// SetColor gives the copy i a color of its own, in place of the material's; the zero value takes it away.
//
// Flutter: no counterpart
func (in *Instances) SetColor(i int, c ui.Color) {
	in.check(i)
	b := in.colors[4*i : 4*i+4]
	if c == (ui.Color{}) {
		clear(b)
	} else {
		u := func(v float64) byte { return byte(min(max(v, 0), 1)*255 + 0.5) }
		b[0], b[1], b[2], b[3] = u(float64(c.R)), u(float64(c.G)), u(float64(c.B)), 255
	}
	in.colorVersion++
	in.changed()
}

// Bounds is a box of the world that holds the copies that are drawn: the one of the options, or one made of their positions.
//
// Flutter: no counterpart
func (in *Instances) Bounds() vecmath.Box3 {
	if in.fixed.IsSome() {
		return in.fixed.Value()
	}
	if in.boxStale {
		in.boxStale = false
		in.box = vecmath.EmptyBox3()
		if in.count > 0 && !in.mesh.local.IsEmpty() {
			lo, hi := [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}, [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
			for i := 0; i < in.count; i++ {
				b := in.data[i*matrixStride+48 : i*matrixStride+60 : i*matrixStride+60]
				for k := 0; k < 3; k++ {
					v := math.Float32frombits(binary.LittleEndian.Uint32(b[4*k:]))
					if v < lo[k] {
						lo[k] = v
					}
					if v > hi[k] {
						hi[k] = v
					}
				}
			}
			// A mesh turns about its own origin: its farthest point, with the largest scale.
			pad := (in.mesh.sphere.Center.Length() + in.mesh.sphere.Radius) * in.scale
			at := func(v [3]float32, pad float64) vecmath.Vec3 {
				return in.origin.Add(vecmath.Vec3{X: float64(v[0]) + pad, Y: float64(v[1]) + pad, Z: float64(v[2]) + pad})
			}
			in.box = vecmath.Box3{Min: at(lo, -pad), Max: at(hi, pad)}
		}
	}
	return in.box
}

// check panics in debug builds for a copy that is not there.
func (in *Instances) check(i int) {
	if foundation.DebugMode && (i < 0 || i >= in.Capacity()) {
		panic(errors.New(TagInstancesInvalid, "a copy is one of the capacity", "copy", i, "capacity", in.Capacity()))
	}
}

// write puts a transform into the matrix of a copy.
func (in *Instances) write(i int, m vecmath.Mat4) {
	if s := in.shift; s != (vecmath.Vec3{}) {
		m = m.Mul(vecmath.NewMat4Translation(s))
	}
	for c := 0; c < 3; c++ {
		if l := m[4*c]*m[4*c] + m[4*c+1]*m[4*c+1] + m[4*c+2]*m[4*c+2]; l > in.scale*in.scale {
			in.scale = math.Sqrt(l)
		}
	}
	m[12], m[13], m[14] = m[12]-in.origin.X*m[15], m[13]-in.origin.Y*m[15], m[14]-in.origin.Z*m[15]
	f := m.Float32()
	putMat(in.data, i*matrixStride, &f)
}

// touched is told that the matrix of a copy changed.
func (in *Instances) touched(i int) { in.touchedRange(i, i+1) }

// touchedRange is told that the matrices of the copies lo to hi-1 changed.
func (in *Instances) touchedRange(lo, hi int) {
	in.widen(lo, hi)
	in.version++
	if !in.told || !in.boxStale {
		in.changed()
	}
}

// widen adds the copies lo to hi-1 to those that changed since the last upload.
func (in *Instances) widen(lo, hi int) {
	if in.lo >= in.hi {
		in.lo, in.hi = lo, hi
	} else {
		in.lo, in.hi = min(in.lo, lo), max(in.hi, hi)
	}
}

// changed tells the scene of the first change since a frame was drawn, or since the box was asked for.
func (in *Instances) changed() {
	known := !in.boxStale
	in.boxStale = true
	if in.scene != nil && (!in.told || known) {
		in.told = true
		in.scene.NotifyListeners()
	}
}

// AddInstances puts instances in the scene. An Instances is in one scene at a time: one that is in another scene is moved.
//
// Flutter: no counterpart
func (s *Scene) AddInstances(instances ...*Instances) {
	for _, in := range instances {
		if in.scene == s {
			continue
		}
		if in.scene != nil {
			in.scene.RemoveInstances(in)
		}
		in.scene = s
		s.instances = append(s.instances, in)
		s.retainMaterial(in.material)
	}
	s.NotifyListeners()
}

// RemoveInstances takes instances out of the scene.
//
// Flutter: no counterpart
func (s *Scene) RemoveInstances(instances ...*Instances) {
	for _, in := range instances {
		if i := slices.Index(s.instances, in); i >= 0 {
			s.instances = slices.Delete(s.instances, i, i+1)
			s.releaseMaterial(in.material)
			in.scene, in.told = nil, false
		}
	}
	s.NotifyListeners()
}

// Instances are the instances of the scene, in the order they were added. Do not change the slice.
//
// Flutter: no counterpart
func (s *Scene) Instances() []*Instances { return s.instances }

// instancesGPU is what a renderer holds for an Instances.
type instancesGPU struct {
	in           *Instances
	matrices     *gpu.Buffer
	colors       *gpu.Buffer
	version      uint64
	colorVersion uint64
	// record is the record in the uniforms where the frame's data of the instances are, and draw whether this frame draws them.
	record int
	draw   bool
}

func (g *instancesGPU) release() {
	for _, b := range []*gpu.Buffer{g.matrices, g.colors} {
		if b != nil {
			b.Release()
		}
	}
	*g = instancesGPU{}
}

// planInstances brings the buffers of the scene's instances up to date, and gives each of those in view the records of its frame's data.
func (r *Renderer) planInstances(frustum *vecmath.Frustum, faces bool, records *int) {
	r.insts = slices.DeleteFunc(r.insts, func(g *instancesGPU) bool {
		if g.in.scene == r.scene {
			return false
		}
		g.release()
		return true
	})
	for _, in := range r.scene.instances {
		in.told = false
		i := slices.IndexFunc(r.insts, func(g *instancesGPU) bool { return g.in == in })
		if i < 0 {
			i = len(r.insts)
			r.insts = append(r.insts, &instancesGPU{in: in})
		}
		g := r.insts[i]
		g.draw = faces && in.visible && in.count > 0 && in.layers&r.layers != 0
		if !g.draw {
			r.stats.Hidden += in.count
			continue
		}
		// A box that is known culls the copies. One that would have to be made does not: that is a walk over them.
		if (in.fixed.IsSome() || !in.boxStale) && !frustum.IntersectsBox(in.Bounds()) {
			r.stats.Culled += in.count
			g.draw = false
			continue
		}
		if err := r.uploadInstances(g); err != nil {
			slog.Error("viewport3d: instances could not be uploaded", "err", err)
			g.draw = false
			continue
		}
		// The frame's data are two records long.
		g.record = *records
		r.record(g.record + 1)
		*records += 2
	}
}

// uploadInstances writes the copies that changed.
func (r *Renderer) uploadInstances(g *instancesGPU) error {
	in, q := g.in, r.dev.Queue()
	if g.matrices == nil {
		var err error
		if g.matrices, err = r.dev.NewBuffer(gpu.BufferDesc{Label: "viewport3d instances", Size: len(in.data), Usage: gpu.BufferUsageVertex | gpu.BufferUsageCopyDst}); err != nil {
			return err
		}
		if g.colors, err = r.dev.NewBuffer(gpu.BufferDesc{Label: "viewport3d instance colors", Size: len(in.colors), Usage: gpu.BufferUsageVertex | gpu.BufferUsageCopyDst}); err != nil {
			return err
		}
		g.version, g.colorVersion = ^uint64(0), ^uint64(0)
	}
	if g.version != in.version {
		lo, hi := in.lo, in.hi
		if g.version != in.base { // another renderer took the changes before these
			lo, hi = 0, in.Capacity()
		}
		if lo < hi {
			q.WriteBuffer(g.matrices, lo*matrixStride, in.data[lo*matrixStride:hi*matrixStride])
		}
		g.version, in.base, in.lo, in.hi = in.version, in.version, 0, 0
	}
	if g.colorVersion != in.colorVersion {
		q.WriteBuffer(g.colors, 0, in.colors)
		g.colorVersion = in.colorVersion
	}
	return nil
}

// writeInstances writes the frame's data of the instances: the frame's, with the camera relative to their origin in the matrix of the view.
func (r *Renderer) writeInstances(rot *vecmath.Mat4, eye vecmath.Vec3) {
	var mv [16]float32
	for _, g := range r.insts {
		if g.draw {
			off := itemBase + g.record*uniformAlign
			copy(r.ubytes[off:], r.ubytes[:frameUniformSize])
			origin := vecmath.NewMat4Translation(g.in.origin)
			modelView(rot, eye, &origin, &mv)
			putMat(r.ubytes, off+frameViewOffset, &mv)
		}
	}
}

// drawInstances draws the opaque instances, or the transparent ones.
func (r *Renderer) drawInstances(pass *gpu.RenderPass, base pipeKey, basePipe *gpu.RenderPipeline, hiddenLine, transparent bool) {
	for _, g := range r.insts {
		if !g.draw {
			continue
		}
		material := g.in.material
		if hiddenLine {
			material = r.fill
		}
		s := surfaceOf(material)
		if s.Transparent() != transparent {
			continue
		}
		mesh := r.meshState(g.in.mesh)
		mat := r.materialState(material, basePipe)
		pk := base
		pk.kind, pk.variant, pk.noCull, pk.blend = pipeInstances, mesh.variant, s.doubleSided, transparent
		pipe := r.pipeline(pk)
		if mesh.pos == nil || mat.group == nil || pipe == nil {
			continue
		}
		pass.SetBindGroup(0, r.frameGroup, uint32(itemBase+g.record*uniformAlign))
		pass.SetPipeline(pipe)
		pass.SetBindGroup(1, mat.group, 0)
		r.bindMesh(pass, mesh)
		slot := 1 + bits.OnesCount8(mesh.variant)
		pass.SetVertexBuffer(slot, g.matrices, 0)
		pass.SetVertexBuffer(slot+1, g.colors, 0)
		if mesh.index != nil {
			pass.DrawIndexed(mesh.count, g.in.count, 0, 0, 0)
		} else {
			pass.Draw(mesh.count, g.in.count, 0, 0)
		}
		r.stats.Items += g.in.count
		r.stats.Instances += g.in.count
		r.stats.Draws++
		r.stats.Batches++
	}
}
