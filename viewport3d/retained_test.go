package viewport3d_test

import (
	"slices"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
	. "github.com/rm4n0s/glutter/widgets"
)

// retainedRig is a view of a scene of 400 boxes that share a mesh (or have one each), after the frames that it takes to keep them
// on the GPU.
func retainedRig(t *testing.T, compat, separate bool) (*drawRig, []*viewport3d.Item) {
	t.Helper()
	scene := viewport3d.NewScene()
	mat := viewport3d.NewPhongMaterial()
	shared := scenetest.Box(0.1, 0.1, 0.1)
	for i := 0; i < 400; i++ {
		mesh := shared
		if separate {
			mesh = scenetest.Box(0.1, 0.1, 0.1+float32(i)*0.0001)
		}
		scene.Add(viewport3d.NewItem(mesh, mat, at(float64(i%20)*0.2-2, float64(i/20)*0.2-2, 0)))
	}
	rig := newDrawRig(t, compat, scene, scenetest.Isometric(scene, 200, 100))
	rig.cam.FitTo(scene.Bounds())
	for i := 0; i < 6; i++ {
		rig.redraw()
	}
	return rig, slices.Clone(scene.Items())
}

// bytesWritten is what the last frame wrote into buffers and textures, without the frame's own data.
func (d *drawRig) bytesWritten() int {
	n := 0
	for _, w := range d.rec.Device().Writes {
		n += len(w.Data)
	}
	return n
}

func TestTheItemsOfAStillSceneStayOnTheGPU(t *testing.T) {
	for _, separate := range []bool{false, true} {
		eachDevice(t, func(t *testing.T, compat bool) {
			rig, items := retainedRig(t, compat, separate)
			rig.cam.Orbit(0.01, 0)
			calls := rig.redraw()
			st := rig.r.Stats()
			if st.Items != 400 || st.Draws == 0 || st.Draws > 3 {
				t.Errorf("a frame of 400 items after the camera moved: %+v, want all of them in a few draws", st)
			}
			// The uniforms of the frame, and nothing for the items.
			if n := rig.bytesWritten(); n > 4096 {
				t.Errorf("the frame wrote %d bytes", n)
			}
			if n := countCalls(calls, "WriteTextureRegion"); n != 0 {
				t.Errorf("the frame wrote %d textures", n)
			}
			items[7].SetTransform(vecmath.NewMat4Translation(vecmath.Vec3{X: 0.5}))
			rig.redraw()
			if n := rig.bytesWritten(); n > 4096+96 {
				t.Errorf("a frame in which one item moved wrote %d bytes", n)
			}
		})
	}
}

// TestARetainedItemFollowsItsChanges: after each change the frame draws what the scene has, counted by the items drawn.
func TestARetainedItemFollowsItsChanges(t *testing.T) {
	red := viewport3d.NewPhongMaterial(viewport3d.PhongOpts{Color: ui.NewColor(0xFFFF0000)})
	glass := viewport3d.NewPhongMaterial(viewport3d.PhongOpts{Color: ui.NewColor(0x80FF0000)})
	tests := []struct {
		name   string
		change func(s *viewport3d.Scene, items []*viewport3d.Item)
		// items is how many are drawn, and draws the number of draws more than for the still scene.
		items, draws int
	}{
		{"hidden", func(_ *viewport3d.Scene, it []*viewport3d.Item) { it[3].SetVisible(false) }, 399, 0},
		{"hidden and shown", func(_ *viewport3d.Scene, it []*viewport3d.Item) { it[3].SetVisible(false); it[3].SetVisible(true) }, 400, 0},
		{"removed", func(s *viewport3d.Scene, it []*viewport3d.Item) { s.Remove(it[3], it[5]) }, 398, 0},
		{"removed and added", func(s *viewport3d.Scene, it []*viewport3d.Item) { s.Remove(it[3]); s.Add(it[3]) }, 400, 0},
		{"selected", func(s *viewport3d.Scene, it []*viewport3d.Item) { s.Select(it[3]) }, 400, 1},
		{"another material", func(_ *viewport3d.Scene, it []*viewport3d.Item) { it[3].SetMaterial(red) }, 400, 1},
		{"a transparent material", func(_ *viewport3d.Scene, it []*viewport3d.Item) { it[3].SetMaterial(glass) }, 400, 1},
		{"another mesh", func(_ *viewport3d.Scene, it []*viewport3d.Item) { it[3].SetMesh(scenetest.Sphere(0.1, 8, 6)) }, 400, 1},
		{"another layer", func(_ *viewport3d.Scene, it []*viewport3d.Item) { it[3].SetLayers(2) }, 400, 0},
		{"a new item", func(s *viewport3d.Scene, _ []*viewport3d.Item) {
			s.Add(viewport3d.NewItem(scenetest.Box(0.2, 0.2, 0.2), red))
		}, 401, 1},
		{"a color of the material", func(_ *viewport3d.Scene, it []*viewport3d.Item) {
			it[0].Material().(*viewport3d.PhongMaterial).SetColor(ui.NewColor(0xFF00FF00))
		}, 400, 0},
		{"a scene without items", func(s *viewport3d.Scene, _ []*viewport3d.Item) { s.Clear() }, 0, -1},
	}
	for _, separate := range []bool{false, true} {
		for _, tt := range tests {
			t.Run(tt.name+map[bool]string{true: ", merged meshes"}[separate], func(t *testing.T) {
				rig, items := retainedRig(t, false, separate)
				before := rig.r.Stats().Draws
				tt.change(rig.scene, items)
				for frame := 0; frame < 6; frame++ { // also after the frames that it takes to keep the items again
					rig.redraw()
					if st := rig.r.Stats(); st.Items != tt.items || st.Draws-before != tt.draws && tt.draws >= 0 || tt.draws < 0 && st.Draws != 0 {
						t.Fatalf("frame %d: %+v (%d draws before), want %d items and %d draws more", frame, st, before, tt.items, tt.draws)
					}
				}
			})
		}
	}
}

// TestAMaterialThatTurnsTransparentLeavesTheRetainedItems: every item of the material is then sorted back to front, and comes back.
func TestAMaterialThatTurnsTransparentLeavesTheRetainedItems(t *testing.T) {
	for _, separate := range []bool{false, true} {
		rig, items := retainedRig(t, false, separate)
		mat := items[0].Material().(*viewport3d.PhongMaterial)
		mat.SetTransparent(true)
		rig.redraw()
		if st := rig.r.Stats(); st.Items != 400 || st.Draws != 400 {
			t.Errorf("transparent: %+v, want a draw for each item", st)
		}
		mat.SetTransparent(false)
		rig.redraw()
		if st := rig.r.Stats(); st.Items != 400 || st.Draws > 3 {
			t.Errorf("opaque again: %+v", st)
		}
	}
}

// TestTheRetainedItemsFollowAnEyeThatGoesFar: the matrices stay exact near the eye, far from the origin too.
func TestTheRetainedItemsFollowAnEyeThatGoesFar(t *testing.T) {
	rig, items := retainedRig(t, false, false)
	far := scenetest.FarOrigin
	for i, it := range items {
		it.SetTransform(vecmath.NewMat4Translation(far.Add(vecmath.Vec3{X: float64(i%20) * 0.2, Y: float64(i/20) * 0.2})))
	}
	rig.cam.SetBounds(rig.scene.Bounds())
	rig.cam.FitTo(rig.scene.Bounds())
	rig.redraw()
	var inst []byte
	for _, w := range rig.rec.Device().Writes {
		if len(w.Data) == 400*96 {
			inst = w.Data
		}
	}
	if inst == nil {
		t.Fatal("the records were not written again")
	}
	for i := 0; i < 400; i++ {
		// The translation of each record is relative to the eye: a few units, not 50 km.
		for _, off := range []int{48, 52, 56} {
			if v := floatAt(inst, i*96+off); v < -1000 || v > 1000 {
				t.Fatalf("record %d is at %v: not relative to the eye", i, v)
			}
		}
	}
	if st := rig.r.Stats(); st.Items != 400 || st.Culled != 0 {
		t.Errorf("%+v", st)
	}
}

func TestTheRetainedItemsOutOfViewAreCulled(t *testing.T) {
	rig, _ := retainedRig(t, false, false)
	rig.cam.SetTarget(vecmath.Vec3{X: 1000})
	rig.redraw()
	if st := rig.r.Stats(); st.Items != 0 || st.Culled != 400 || st.Draws != 0 {
		t.Errorf("%+v, want every item culled", st)
	}
}

// TestMovingManyItemsTellsTheCameraTheBoundsOnce: a view learns the bounds of its scene at the start of the next frame, and not at
// each move, which cost a walk over the scene; who asks the camera before gets the new bounds.
func TestMovingManyItemsTellsTheCameraTheBoundsOnce(t *testing.T) {
	scene := viewport3d.NewScene()
	mesh, mat := scenetest.Box(1, 1, 1), viewport3d.NewPhongMaterial()
	for i := 0; i < 50; i++ {
		scene.Add(viewport3d.NewItem(mesh, mat, at(float64(i), 0, 0)))
	}
	cam := viewport3d.NewCamera()
	ts := newGPUTester(t, false, gluttertest.Opts{})
	ts.PumpWidget(NewCenter(NewSizedBox(viewport3d.NewView(scene, cam), SizedBoxOpts{Width: foundation.Some(200.0), Height: foundation.Some(100.0)})))
	told := 0
	cam.AddListener(func() { told++ })
	for i, it := range scene.Items() {
		it.SetTransform(vecmath.NewMat4Translation(vecmath.Vec3{X: float64(i), Y: 10}))
	}
	if b := cam.Bounds(); b.Min.Y != 9.5 || b.Max.Y != 10.5 || told != 0 {
		t.Errorf("after the moves the camera's bounds are %v and it told its listeners %d times", b, told)
	}
	ts.Pump(16 * time.Millisecond)
	ts.Pump(16 * time.Millisecond)
	if b := cam.Bounds(); told != 1 || b.Min.Y != 9.5 {
		t.Errorf("the camera told its listeners %d times, want once (%v)", told, b)
	}
}

// TestTheRetainedItemsFollowTheDisplayMode: the edges of all the items are a draw or two, and come and go with the mode.
func TestTheRetainedItemsFollowTheDisplayMode(t *testing.T) {
	for _, separate := range []bool{false, true} {
		rig, items := retainedRig(t, false, separate)
		for i, mode := range []viewport3d.DisplayMode{viewport3d.DisplayModeShadedWithEdges, viewport3d.DisplayModeShaded, viewport3d.DisplayModeShadedWithEdges} {
			rig.scene.SetStyle(viewport3d.SceneStyle{DisplayMode: mode})
			rig.redraw()
			st := rig.r.Stats()
			if edges := mode == viewport3d.DisplayModeShadedWithEdges; st.Items != 400 || st.Draws > 5 || edges != (st.EdgeDraws > 0) {
				t.Errorf("mode %d: %+v, want 400 items in a few draws", i, st)
			}
		}
		// A selected item has its edges by itself.
		rig.scene.Select(items[9])
		rig.redraw()
		if st := rig.r.Stats(); st.Items != 400 || st.EdgeDraws != 2 {
			t.Errorf("selected: %+v", st)
		}
		rig.scene.SetStyle(viewport3d.SceneStyle{DisplayMode: viewport3d.DisplayModeWireframe})
		rig.redraw()
		if st := rig.r.Stats(); st.EdgeDraws != 400 {
			t.Errorf("wireframe: %+v, want the edges of each item", st)
		}
	}
}

// TestRetainedPBRItemsAndTheirShadows: PBR items and their shadows are a few draws, as Phong items are, and an item that moves is
// written by itself.
func TestRetainedPBRItemsAndTheirShadows(t *testing.T) {
	eachDevice(t, func(t *testing.T, compat bool) {
		scene := viewport3d.NewScene()
		scene.SetStyle(viewport3d.SceneStyle{Lights: []viewport3d.DirectionalLight{{Direction: vecmath.Vec3{X: 1, Y: 1, Z: 0.3}}}, Shadow: viewport3d.ShadowStyle{Enabled: true}})
		items := manyItems(viewport3d.NewPBRMaterial(), viewport3d.NewPhongMaterial())
		scene.Add(items...)
		rig := newDrawRig(t, compat, scene, frontCamera())
		rig.cam.FitTo(scene.Bounds())
		for i := 0; i < 6; i++ {
			rig.redraw()
		}
		calls := rig.redraw()
		if st := rig.r.Stats(); st.Items != 400 || st.Draws > 8 {
			t.Errorf("%+v, want 400 items in a few draws", st)
		}
		if n := countCalls(calls, "DrawIndexed") + countCalls(calls, "Draw"); n > 16 {
			t.Errorf("the frame has %d draws with those of the shadow map and the tone mapping", n)
		}
		items[4].SetTransform(vecmath.NewMat4Translation(vecmath.Vec3{X: 0.5}))
		rig.redraw()
		if st := rig.r.Stats(); st.Items != 400 || st.Draws > 10 {
			t.Errorf("after an item moved: %+v", st)
		}
	})
}
