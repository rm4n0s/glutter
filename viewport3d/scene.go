package viewport3d

import (
	"math"
	"slices"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
)

// DisplayMode is how the meshes of triangles of a scene are drawn (SPEC §27.8).
//
// Flutter: no counterpart
type DisplayMode int

const (
	// DisplayModeUnspecified is the zero value: shaded.
	DisplayModeUnspecified DisplayMode = iota
	// DisplayModeShaded draws the faces with their materials.
	DisplayModeShaded
	// DisplayModeShadedWithEdges draws the faces and, over them, the feature edges (FeatureEdges, in the scene's edge style).
	DisplayModeShadedWithEdges
	// DisplayModeWireframe draws every edge of the triangles as a line and no faces; nothing hides anything.
	DisplayModeWireframe
	// DisplayModeHiddenLine draws the feature edges that a face does not hide, the faces being drawn in the background color.
	DisplayModeHiddenLine
)

// String names the mode.
//
// Flutter: no counterpart
func (m DisplayMode) String() string {
	switch m {
	case DisplayModeShadedWithEdges:
		return "shaded with edges"
	case DisplayModeWireframe:
		return "wireframe"
	case DisplayModeHiddenLine:
		return "hidden line"
	}
	return "shaded"
}

// DirectionalLight is a light that shines from one direction onto the whole scene.
//
// Flutter: no counterpart
type DirectionalLight struct {
	// Direction points from the scene to the light, in the world's coordinates; it need not have length 1.
	Direction vecmath.Vec3
	// Color is the color of the light; the zero value stands for white.
	Color ui.Color
	// Intensity multiplies the color; the default is 1.
	Intensity float64
}

// maxLights is how many directional lights a scene has.
const maxLights = 4

// SceneStyle is how a scene looks, apart from its items: the background, the display mode, the light and the edges. The zero
// value is the default.
//
// Flutter: no counterpart
type SceneStyle struct {
	// Background is the color the view is cleared to; the default is a dark gray-blue. Some(ui.Color{}) is transparent.
	Background foundation.Opt[ui.Color]
	// DisplayMode is how the triangles are drawn; the default is shaded.
	DisplayMode DisplayMode
	// Ambient is the light that comes from everywhere, from 0 to 1; the default is 0.3.
	Ambient foundation.Opt[float64]
	// HeadLight is the strength of the light at the camera, from 0 to 1; the default is 0.7. The CAD default (SPEC §27.8):
	// a face that looks at the camera has its color as it is.
	HeadLight foundation.Opt[float64]
	// Lights are up to 4 directional lights, added to the light at the camera.
	Lights []DirectionalLight
	// EdgeAngle is the angle in radians over which the edge between two triangles is a feature edge; the default is 30 degrees.
	EdgeAngle foundation.Opt[float64]
	// EdgeColor is the color of the edges; the default is near black over faces, and where the edges are drawn against the
	// background (wireframe, hidden line) it is the one of the two, near black or near white, that contrasts with it.
	EdgeColor foundation.Opt[ui.Color]
	// EdgeWidth is the width of the edges in logical pixels; the default is 1.
	EdgeWidth float64
	// Section is how the cut of the section planes looks (Scene.SetSectionPlanes).
	Section SectionStyle
	// Selection is how the selected items look (Item.SetSelected).
	Selection SelectionStyle
	// Grid is the infinite grid; none by default.
	Grid GridStyle
	// Environment is the light of the sky for the PBR materials; nil is the neutral studio that the renderer makes (SPEC §28.5).
	Environment *Environment
	// EnvironmentIntensity multiplies the light of the environment; the default is 1.
	EnvironmentIntensity foundation.Opt[float64]
	// Shadow is the directional shadow map of the PBR materials.
	Shadow ShadowStyle
	// ToneMapping is the curve that turns the float image of the PBR materials into colors; the default is the Khronos PBR
	// Neutral one.
	ToneMapping ToneMapping
	// Exposure multiplies the radiance before the tone mapping; the default is 1.
	Exposure foundation.Opt[float64]
}

const (
	defaultAmbient   = 0.3
	defaultHeadLight = 0.7
	defaultEdgeAngle = 30 * math.Pi / 180
)

var (
	defaultBackground = ui.NewColor(0xFF22272E)
	defaultEdgeColor  = ui.NewColor(0xFF0B0E12)
	lightEdgeColor    = ui.NewColor(0xFFDCE3EA)
)

// resolved is a SceneStyle with its defaults filled in.
type resolvedStyle struct {
	background ui.Color
	mode       DisplayMode
	ambient    float64
	headLight  float64
	lights     []DirectionalLight
	edgeAngle  float64
	edgeColor  ui.Color
	edgeWidth  float64
	section    resolvedSection
	selection  resolvedSelection
	grid       resolvedGrid
	// environment is the scene's environment, and envIntensity the strength of its light.
	environment  *Environment
	envIntensity float64
	shadow       resolvedShadow
	tone         resolvedTone
}

// resolve fills in the defaults of the style.
func (s SceneStyle) resolve() resolvedStyle {
	r := resolvedStyle{
		background: s.Background.OrElse(defaultBackground),
		mode:       s.DisplayMode,
		ambient:    s.Ambient.OrElse(defaultAmbient),
		headLight:  s.HeadLight.OrElse(defaultHeadLight),
		edgeAngle:  s.EdgeAngle.OrElse(defaultEdgeAngle),
		edgeColor:  defaultEdgeColor,
		edgeWidth:  s.EdgeWidth,
	}
	if r.mode == DisplayModeUnspecified {
		r.mode = DisplayModeShaded
	}
	if c, ok := s.EdgeColor.Get(); ok {
		r.edgeColor = c
	} else if (r.mode == DisplayModeWireframe || r.mode == DisplayModeHiddenLine) && r.background.ComputeLuminance() < 0.4 {
		r.edgeColor = lightEdgeColor
	}
	if r.edgeWidth <= 0 {
		r.edgeWidth = defaultLineWidth
	}
	n := len(s.Lights)
	if n > maxLights {
		n = maxLights
	}
	r.lights = s.Lights[:n]
	r.section = s.Section.resolve(r.edgeColor, r.edgeWidth)
	r.selection = s.Selection.resolve()
	r.grid = s.Grid.resolve(r.background)
	r.environment, r.envIntensity = s.Environment, s.EnvironmentIntensity.OrElse(1)
	r.shadow = s.Shadow.resolve()
	r.tone = resolveTone(s.ToneMapping, s.Exposure)
	return r
}

// AllLayers is the layer mask of an item or a view that is in every layer.
//
// Flutter: no counterpart
const AllLayers = ^uint32(0)

// Item is one thing a scene draws: a mesh with a material, a transform in float64, a visibility, a pick ID and a layer mask
// (SPEC §27.8). Create it with NewItem, add it to a scene, and change it with its setters: every change draws the scene's
// views again.
//
// Flutter: no counterpart
type Item struct {
	scene     *Scene
	mesh      *Mesh
	material  Material
	transform vecmath.Mat4
	visible   bool
	pickID    uint32
	layers    uint32
	selected  bool
	// skin and morphWeights are the skeleton and the morph target weights of a mesh that has joints or morph targets
	// (PBRMaterial).
	skin         *Skin
	morphWeights []float32

	// model is the transform of the mesh's vertices: the item's transform after the translation to the mesh's origin.
	model vecmath.Mat4
	// sphere is the bounding sphere of the item in the world, for culling and for sorting transparent items.
	sphere vecmath.Sphere
	// world is the box of the mesh in the world (Bounds), made with model. boxStale says that the item moved since: the box is
	// made again when something asks for it (Scene.settle), so that a move costs little.
	// placeStale is the same of model and sphere, which are made when a frame or a pick first needs them (placed).
	world                vecmath.Box3
	boxStale, placeStale bool
	// seq counts the changes of the item, which the renderers compare (retained.go), and mark is what a renderer marks the items
	// it has with, for a moment (Scene.marks).
	// look counts the changes that are not a move.
	seq, look, mark uint64
}

// ItemOpts are the optional parameters of NewItem.
//
// Flutter: no counterpart
type ItemOpts struct {
	// Transform is the item's transform in the world, in float64; the default is the identity.
	Transform foundation.Opt[vecmath.Mat4]
	// Hidden makes the item invisible.
	Hidden bool
	// PickID is the number that picking reports for the item (SPEC §27.8); 0 is "nothing".
	PickID uint32
	// Layers is a bit mask of the layers the item is in; the default (0) is all of them.
	Layers uint32
}

// TagItemInvalid is the tag of the panic of NewItem and Item.SetMaterial for a mesh and a material that do not go together
// (a mesh of lines with a material of triangles, ...), or for a missing mesh or material. Programmer errors panic in debug
// builds (SPEC §14).
//
// Flutter: no counterpart
const TagItemInvalid = "ItemInvalid"

// NewItem creates an item that draws the mesh with the material. A mesh of triangles takes an UnlitMaterial, a
// PhongMaterial or a PBRMaterial, a mesh of lines a LineMaterial and a mesh of points a PointMaterial.
//
// Flutter: no counterpart
func NewItem(mesh *Mesh, material Material, opts ...ItemOpts) *Item {
	o := firstOpts(opts)
	checkItem(mesh, material)
	it := &Item{mesh: mesh, material: material, transform: vecmath.Mat4Identity(), visible: !o.Hidden, pickID: o.PickID, layers: o.Layers}
	if o.Transform.IsSome() {
		it.transform = o.Transform.Value()
	}
	if it.layers == 0 {
		it.layers = AllLayers
	}
	it.update()
	return it
}

// checkItem panics, in debug builds, when a mesh and a material do not go together.
func checkItem(mesh *Mesh, material Material) {
	if !foundation.DebugMode {
		return
	}
	switch {
	case mesh == nil:
		panic(errors.New(TagItemInvalid, "an item has a mesh"))
	case material == nil:
		panic(errors.New(TagItemInvalid, "an item has a material"))
	case material.primitive() != mesh.Primitive():
		panic(errors.New(TagItemInvalid, "the material does not draw the primitive of the mesh", "mesh", mesh.Primitive().String(), "material", material.primitive().String()))
	}
}

// update makes the model matrix, the bounding sphere and the box of the item.
func (it *Item) update() {
	it.place()
	it.updateBox()
}

// place makes the model matrix and the bounding sphere of the item.
func (it *Item) place() {
	it.placeStale = false
	it.model = it.transform
	if o := it.mesh.data.Origin; o != (vecmath.Vec3{}) {
		it.model = it.transform.Mul(vecmath.NewMat4Translation(o))
	}
	it.sphere = vecmath.Sphere{}
	if s := it.mesh.sphere; !it.mesh.local.IsEmpty() {
		// The sphere around the center of the mesh's box, with the item's transform.
		m := &it.model
		// (Comparisons, because max of float64 numbers is a call on wasm.)
		scale := m[0]*m[0] + m[1]*m[1] + m[2]*m[2]
		if v := m[4]*m[4] + m[5]*m[5] + m[6]*m[6]; v > scale {
			scale = v
		}
		if v := m[8]*m[8] + m[9]*m[9] + m[10]*m[10]; v > scale {
			scale = v
		}
		it.sphere = vecmath.Sphere{Center: m.TransformPoint(s.Center), Radius: s.Radius * math.Sqrt(scale)}
	}
}

// placed returns the item with the model matrix and the sphere of its transform.
func (it *Item) placed() *Item {
	if it.placeStale {
		it.place()
	}
	return it
}

// updateBox makes the box of the item in the world.
func (it *Item) updateBox() {
	it.placed()
	it.boxStale = false
	it.world = it.mesh.local
	if !it.world.IsEmpty() {
		it.world = it.world.Transform(it.model)
	}
}

// changed tells the scene that the item changed.
func (it *Item) changed(boundsChanged bool) {
	if it.scene != nil {
		it.scene.itemChanged(it, boundsChanged)
	}
}

// visibleBounds is the box that the item adds to the bounds of its scene: Bounds when it is visible, empty when not.
func (it *Item) visibleBounds() vecmath.Box3 {
	if !it.visible {
		return vecmath.EmptyBox3()
	}
	return it.Bounds()
}

// moved tells the scene that the box the item adds to its bounds was old and is now visibleBounds.
func (it *Item) moved(old vecmath.Box3) {
	if it.scene != nil {
		it.scene.itemMoved(it, old, it.visibleBounds())
	}
}

// Mesh is the item's mesh.
//
// Flutter: no counterpart
func (it *Item) Mesh() *Mesh { return it.mesh }

// Material is the item's material.
//
// Flutter: no counterpart
func (it *Item) Material() Material { return it.material }

// SetMaterial changes the material.
//
// Flutter: no counterpart
func (it *Item) SetMaterial(m Material) {
	if it.material == m {
		return
	}
	checkItem(it.mesh, m)
	if it.scene != nil {
		it.scene.releaseMaterial(it.material)
		it.scene.retainMaterial(m)
	}
	it.material = m
	it.changed(false)
}

// SetMesh changes the mesh (of the same primitive as the material).
//
// Flutter: no counterpart
func (it *Item) SetMesh(m *Mesh) {
	if it.mesh == m {
		return
	}
	checkItem(m, it.material)
	old := it.visibleBounds()
	it.mesh = m
	it.update()
	it.moved(old)
}

// Transform is the item's transform in the world.
//
// Flutter: no counterpart
func (it *Item) Transform() vecmath.Mat4 { return it.transform }

// SetTransform changes the transform, in float64.
//
// Flutter: no counterpart
func (it *Item) SetTransform(t vecmath.Mat4) {
	// (The translation first: it is what most moves change.)
	if it.transform[12] == t[12] && it.transform[13] == t[13] && it.transform[14] == t[14] && it.transform == t {
		return
	}
	it.transform = t
	it.placeStale = true
	if it.scene == nil {
		it.boxStale = true
		return
	}
	it.scene.itemPlaced(it)
}

// Visible says whether the item is drawn.
//
// Flutter: no counterpart
func (it *Item) Visible() bool { return it.visible }

// SetVisible shows or hides the item.
//
// Flutter: no counterpart
func (it *Item) SetVisible(v bool) {
	if it.visible != v {
		old := it.visibleBounds()
		it.visible = v
		it.moved(old)
	}
}

// PickID is the number that picking reports for the item.
//
// Flutter: no counterpart
func (it *Item) PickID() uint32 { return it.pickID }

// SetPickID changes the pick ID.
//
// Flutter: no counterpart
func (it *Item) SetPickID(id uint32) {
	if it.pickID != id {
		it.pickID = id
		it.changed(false)
	}
}

// Layers is the item's layer mask.
//
// Flutter: no counterpart
func (it *Item) Layers() uint32 { return it.layers }

// SetLayers changes the layer mask; 0 stands for all layers.
//
// Flutter: no counterpart
func (it *Item) SetLayers(l uint32) {
	if l == 0 {
		l = AllLayers
	}
	if it.layers != l {
		it.layers = l
		it.changed(false)
	}
}

// Skin is the skeleton that moves the vertices of the item's mesh, or nil.
//
// Flutter: no counterpart
func (it *Item) Skin() *Skin { return it.skin }

// SetSkin gives the item a skeleton, or none (nil). The mesh must have Joints and Weights to be skinned, and its joints must be
// below the skin's JointCount. The items of one skin are drawn again whenever the skin changes.
//
// Flutter: no counterpart
func (it *Item) SetSkin(s *Skin) {
	if it.skin == s {
		return
	}
	if it.scene != nil {
		if it.skin != nil {
			it.scene.releaseListenable(it.skin)
		}
		if s != nil {
			it.scene.retainListenable(s)
		}
	}
	it.skin = s
	it.changed(true)
}

// MorphWeights are the weights of the mesh's morph targets for this item (a copy), or nil for all 0.
//
// Flutter: no counterpart
func (it *Item) MorphWeights() []float32 { return append([]float32(nil), it.morphWeights...) }

// SetMorphWeights sets the weight of each morph target of the mesh, from the first; missing weights are 0 and extra ones are ignored.
//
// Flutter: no counterpart
func (it *Item) SetMorphWeights(w []float32) {
	if slicesEqual(it.morphWeights, w) {
		return
	}
	it.morphWeights = append(it.morphWeights[:0], w...)
	it.changed(false)
}

func slicesEqual(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Bounds is the box of the item in the world, in float64: the mesh's bounds under the item's transform.
//
// Flutter: no counterpart
func (it *Item) Bounds() vecmath.Box3 {
	if it.boxStale {
		if it.scene != nil {
			it.scene.settle()
		} else {
			it.updateBox()
		}
	}
	return it.world
}

// Scene is a flat list of items that the app owns and changes (SPEC §27.8): it is not a scene graph, and an app's own tree of
// parts becomes items with their world transforms. A Scene is a Listenable: any change (an item added, removed or changed,
// a material changed, the style) notifies its listeners, and the views that draw it draw again.
//
// Flutter: no counterpart
type Scene struct {
	foundation.ChangeNotifier
	items []*Item
	// instances are the copies of meshes of the scene (instances.go).
	instances []*Instances
	style     SceneStyle
	rs        resolvedStyle

	bounds      vecmath.Box3
	boundsValid bool
	// moved are the items whose box is stale (Item.boxStale), in the order they moved.
	moved []*Item
	// seq counts the changes of the items, and list is the number of the last change of which items the scene has. A renderer that
	// keeps what it drew compares them with those of its last frame (retained.go).
	seq, list, marks uint64
	// planes are the section planes (section.go).
	planes []vecmath.Plane
	// materials counts the items that use each material, and keeps the one listener that the scene has on it.
	materials map[foundation.Listenable]*materialListener
}

// materialListener is the scene's listener on a material, and the number of items that use the material.
type materialListener struct {
	handle foundation.ListenerHandle
	count  int
}

// NewScene creates an empty scene.
//
// Flutter: no counterpart
func NewScene() *Scene {
	s := &Scene{materials: map[foundation.Listenable]*materialListener{}, bounds: vecmath.EmptyBox3()}
	s.rs = s.style.resolve()
	return s
}

// Add puts items in the scene. An item is in one scene at a time: an item that is in another scene is moved.
//
// Flutter: no counterpart
func (s *Scene) Add(items ...*Item) {
	for _, it := range items {
		if it.scene == s {
			continue
		}
		if prev := it.scene; prev != nil {
			prev.settle()
			if !insideFaces(it.visibleBounds(), prev.bounds) {
				prev.boundsValid = false
			}
			prev.remove(it)
		}
		if it.boxStale { // it moved while it was in no scene
			it.updateBox()
		}
		it.scene, it.mark = s, 0
		s.touch(it)
		s.list = s.seq
		s.items = append(s.items, it)
		s.retainMaterial(it.material)
		if it.skin != nil {
			s.retainListenable(it.skin)
		}
		s.bounds = s.bounds.Union(it.visibleBounds())
	}
	s.NotifyListeners()
}

// Remove takes items out of the scene.
//
// Flutter: no counterpart
func (s *Scene) Remove(items ...*Item) {
	s.settle()
	for _, it := range items {
		if it.scene == s && !insideFaces(it.visibleBounds(), s.bounds) {
			s.boundsValid = false
		}
		s.remove(it)
	}
	s.NotifyListeners()
}

// remove takes an item out without telling the listeners.
func (s *Scene) remove(it *Item) {
	if it.scene != s {
		return
	}
	if i := slices.Index(s.items, it); i >= 0 {
		s.items = slices.Delete(s.items, i, i+1)
	}
	s.releaseMaterial(it.material)
	if it.skin != nil {
		s.releaseListenable(it.skin)
	}
	it.scene = nil
	s.touch(it)
	s.list = s.seq
}

// Clear takes every item and all instances out of the scene.
//
// Flutter: no counterpart
func (s *Scene) Clear() {
	s.settle()
	for _, it := range s.items {
		s.touch(it)
		s.releaseMaterial(it.material)
		if it.skin != nil {
			s.releaseListenable(it.skin)
		}
		it.scene = nil
	}
	s.list = s.seq
	s.items = s.items[:0]
	for _, in := range s.instances {
		s.releaseMaterial(in.material)
		in.scene, in.told = nil, false
	}
	s.instances = nil
	s.boundsValid = false
	s.NotifyListeners()
}

// Items are the items of the scene, in the order they were added. Do not change the slice.
//
// Flutter: no counterpart
func (s *Scene) Items() []*Item { return s.items }

// Style is the style of the scene.
//
// Flutter: no counterpart
func (s *Scene) Style() SceneStyle { return s.style }

// SetStyle changes the style.
//
// Flutter: no counterpart
func (s *Scene) SetStyle(st SceneStyle) {
	s.style = st
	s.rs = st.resolve()
	s.NotifyListeners()
}

// Bounds is the box of the visible items and instances in the world, in float64; empty without them.
//
// Flutter: no counterpart
func (s *Scene) Bounds() vecmath.Box3 {
	s.settle()
	if !s.boundsValid {
		b := vecmath.EmptyBox3()
		for _, it := range s.items {
			if it.visible {
				b = b.Union(it.Bounds())
			}
		}
		s.bounds, s.boundsValid = b, true
	}
	if len(s.instances) == 0 {
		return s.bounds
	}
	b := s.bounds
	for _, in := range s.instances {
		if in.visible {
			b = b.Union(in.Bounds())
		}
	}
	return b
}

// touch numbers a change of an item.
func (s *Scene) touch(it *Item) {
	s.seq++
	it.seq++
	it.look++
}

// itemPlaced is told that an item has another transform. Its box, and what it does to the bounds, are left for settle.
func (s *Scene) itemPlaced(it *Item) {
	s.seq++
	it.seq++
	if !it.boxStale {
		it.boxStale = true
		s.moved = append(s.moved, it)
	}
	s.NotifyListeners()
}

// settle makes the boxes of the items that moved, and brings the bounds up to date with them (growBounds).
func (s *Scene) settle() {
	for i, it := range s.moved {
		s.moved[i] = nil
		old := it.world
		it.updateBox()
		if it.visible {
			s.growBounds(old, it.world)
		}
	}
	s.moved = s.moved[:0]
}

// itemChanged is told that an item of the scene changed.
func (s *Scene) itemChanged(it *Item, boundsChanged bool) {
	s.touch(it)
	if boundsChanged {
		s.boundsValid = false
	}
	s.NotifyListeners()
}

// itemMoved is told that the box an item adds to the bounds was old and is now cur.
func (s *Scene) itemMoved(it *Item, old, cur vecmath.Box3) {
	s.touch(it)
	s.growBounds(old, cur)
	s.NotifyListeners()
}

// growBounds is told that a box of the bounds was old and is now cur. The bounds stay exact without a
// walk over every item when they can: a box that was off every face of the bounds took no part in making them, so the
// bounds of the other items are the same and cur is added to them; only a box that made a face makes the walk again
// (Bounds). A game whose level makes the bounds moves its characters at no cost for the size of the scene.
func (s *Scene) growBounds(old, cur vecmath.Box3) {
	if s.boundsValid {
		if insideFaces(old, s.bounds) {
			s.bounds = s.bounds.Union(cur)
		} else {
			s.boundsValid = false
		}
	}
}

// insideFaces says whether b takes no part in making the bounds: it is empty, or inside them and off all their faces.
func insideFaces(b, bounds vecmath.Box3) bool {
	if b.IsEmpty() {
		return true
	}
	return b.Min.X > bounds.Min.X && b.Min.Y > bounds.Min.Y && b.Min.Z > bounds.Min.Z &&
		b.Max.X < bounds.Max.X && b.Max.Y < bounds.Max.Y && b.Max.Z < bounds.Max.Z
}

// retainMaterial counts an item's use of a material, and listens to it while any item uses it.
func (s *Scene) retainMaterial(m Material) { s.retainListenable(m) }

// releaseMaterial is the end of an item's use of a material.
func (s *Scene) releaseMaterial(m Material) { s.releaseListenable(m) }

// retainListenable counts an item's use of a material or a skin, and listens to it while any item uses it.
func (s *Scene) retainListenable(m foundation.Listenable) {
	l := s.materials[m]
	if l == nil {
		l = &materialListener{handle: m.AddListener(s.NotifyListeners)}
		s.materials[m] = l
	}
	l.count++
}

// releaseListenable is the end of an item's use of a material or a skin.
func (s *Scene) releaseListenable(m foundation.Listenable) {
	l := s.materials[m]
	if l == nil {
		return
	}
	if l.count--; l.count <= 0 {
		m.RemoveListener(l.handle)
		delete(s.materials, m)
	}
}
