package viewport3d_test

import (
	"math"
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

func instancesRig(t *testing.T, compat bool, n int, opts ...viewport3d.InstancesOpts) (*drawRig, *viewport3d.Instances) {
	t.Helper()
	scene := viewport3d.NewScene()
	in := viewport3d.NewInstances(scenetest.Box(0.1, 0.1, 0.1), viewport3d.NewPhongMaterial(), n, opts...)
	for i := 0; i < n; i++ {
		in.SetPosition(i, vecmath.Vec3{X: float64(i%20)*0.2 - 2, Y: float64(i/20)*0.2 - 2})
	}
	scene.AddInstances(in)
	rig := newDrawRig(t, compat, scene, frontCamera())
	rig.cam.FitTo(scene.Bounds())
	rig.redraw()
	return rig, in
}

func TestInstancesAreOneDraw(t *testing.T) {
	eachDevice(t, func(t *testing.T, compat bool) {
		rig, in := instancesRig(t, compat, 400)
		if st := rig.r.Stats(); st.Draws != 1 || st.Instances != 400 || st.Items != 400 {
			t.Errorf("%+v, want one draw of 400", st)
		}
		// A still frame writes nothing for them, and a frame in which one moved writes its matrix.
		rig.redraw()
		still := rig.bytesWritten()
		in.SetPosition(7, vecmath.Vec3{Z: 1})
		rig.redraw()
		if n := rig.bytesWritten(); n != still+64 {
			t.Errorf("a frame in which one copy moved wrote %d bytes, a still one %d", n, still)
		}
		in.SetCount(100)
		rig.redraw()
		if st := rig.r.Stats(); st.Instances != 100 {
			t.Errorf("after SetCount(100): %+v", st)
		}
		in.SetVisible(false)
		rig.redraw()
		if st := rig.r.Stats(); st.Draws != 0 {
			t.Errorf("hidden: %+v", st)
		}
		in.SetVisible(true)
		for _, remove := range []func(){func() { rig.scene.RemoveInstances(in) }, rig.scene.Clear} {
			rig.redraw()
			if st := rig.r.Stats(); st.Draws != 1 {
				t.Errorf("in the scene: %+v", st)
			}
			remove()
			rig.redraw()
			if st := rig.r.Stats(); st.Draws != 0 || len(rig.scene.Instances()) != 0 {
				t.Errorf("removed: %+v", st)
			}
			rig.scene.AddInstances(in)
		}
	})
}

func TestTheBoundsOfInstancesHoldThem(t *testing.T) {
	_, in := instancesRig(t, false, 400)
	b := in.Bounds()
	if b.Min.X > -2.05 || b.Max.X < 1.85 || b.Min.X < -2.4 || b.Max.X > 2.2 {
		t.Errorf("the box is %v", b)
	}
	in.SetTransform(3, vecmath.NewMat4TRS(vecmath.Vec3{X: 50}, vecmath.QuatIdentity(), vecmath.Vec3{X: 4, Y: 4, Z: 4}))
	if b := in.Bounds(); b.Max.X < 50.2 {
		t.Errorf("after a copy moved and grew the box is %v", b)
	}
	fixed := vecmath.NewBox3(vecmath.Vec3{X: -9}, vecmath.Vec3{X: 9})
	in = viewport3d.NewInstances(scenetest.Box(1, 1, 1), viewport3d.NewPhongMaterial(), 3, viewport3d.InstancesOpts{Bounds: foundation.Some(fixed)})
	if in.Bounds() != fixed {
		t.Errorf("the box of the options is not used: %v", in.Bounds())
	}
}

// TestInstancesFarFromTheOriginAreExact: the copies are kept relative to the origin of the options, and the camera too.
func TestInstancesFarFromTheOriginAreExact(t *testing.T) {
	far := scenetest.FarOrigin
	in := viewport3d.NewInstances(scenetest.Box(1, 1, 1), viewport3d.NewPhongMaterial(), 1, viewport3d.InstancesOpts{Origin: far})
	in.SetPosition(0, far.Add(vecmath.Vec3{X: 0.001}))
	scene := viewport3d.NewScene()
	scene.AddInstances(in)
	cam := viewport3d.NewCamera(viewport3d.CameraOpts{Target: far, Distance: 5})
	rig := newDrawRig(t, false, scene, cam)
	for _, w := range rig.rec.Device().Writes {
		if len(w.Data) == 64 {
			if x := floatAt(w.Data, 48); math.Abs(x-0.001) > 1e-6 {
				t.Errorf("the copy is at x %v of the origin, want 0.001", x)
			}
			return
		}
	}
	t.Error("the matrix of the copy was not written")
}

// TestManyMovesOfInstancesTellTheSceneOnce: the listeners hear of the first change, and the next frame draws them all.
func TestManyMovesOfInstancesTellTheSceneOnce(t *testing.T) {
	scene := viewport3d.NewScene()
	in := viewport3d.NewInstances(scenetest.Box(1, 1, 1), viewport3d.NewPhongMaterial(), 50)
	scene.AddInstances(in)
	ts := newGPUTester(t, false, gluttertest.Opts{})
	cam := viewport3d.NewCamera()
	ts.PumpWidget(NewCenter(NewSizedBox(viewport3d.NewView(scene, cam), SizedBoxOpts{Width: foundation.Some(200.0), Height: foundation.Some(100.0)})))
	told := 0
	scene.AddListener(func() { told++ })
	for frame := 1; frame <= 3; frame++ {
		for i := 0; i < 50; i++ {
			in.SetPosition(i, vecmath.Vec3{X: float64(i), Y: float64(10 * frame)})
		}
		if told == 0 || told > 2*frame {
			t.Errorf("frame %d: the scene told its listeners %d times", frame, told)
		}
		if b := cam.Bounds(); b.Min.Y > float64(10*frame)-0.5 || b.Max.Y < float64(10*frame)+0.5 {
			t.Errorf("frame %d: the camera's bounds are %v", frame, b)
		}
		before := countCalls(ts.GPUDevice().Calls(), "BeginRenderPass")
		ts.Pump(16 * time.Millisecond)
		if countCalls(ts.GPUDevice().Calls(), "BeginRenderPass") == before {
			t.Errorf("frame %d: the view did not draw", frame)
		}
	}
}

func TestInstancesOfATransparentMaterialAreDrawnAfterTheItems(t *testing.T) {
	scene := viewport3d.NewScene()
	in := viewport3d.NewInstances(scenetest.Box(1, 1, 1), viewport3d.NewPhongMaterial(viewport3d.PhongOpts{Color: gray(0x80)}), 2)
	in.SetColor(1, ui.NewColor(0xFFFF0000))
	scene.AddInstances(in)
	scene.Add(viewport3d.NewItem(scenetest.Box(1, 1, 1), viewport3d.NewPhongMaterial(), at(0, 0, -2)))
	rig := newDrawRig(t, false, scene, frontCamera())
	var counts []int
	for _, c := range rig.redraw() {
		if n := intAfter(c, "instances="); n > 0 {
			counts = append(counts, n)
		}
	}
	if len(counts) != 2 || counts[0] != 1 || counts[1] != 2 {
		t.Errorf("the draws have %v instances, want the item and then the two copies", counts)
	}
}

// TestSetPositionsIsSetPositionForMany: SetPositions moves the copies of a range as SetPosition moves each, with the origin of
// the options and a mesh of an origin of its own (turned with the copy), and the next frame uploads the matrices of that range
// only (step 73.5).
func TestSetPositionsIsSetPositionForMany(t *testing.T) {
	shifted := func() *viewport3d.Mesh {
		data := viewport3d.MeshData{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Origin: vecmath.Vec3{X: 3, Y: -2, Z: 1}}
		m, err := viewport3d.NewMesh(data)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	tests := []struct {
		name   string
		mesh   func() *viewport3d.Mesh
		origin vecmath.Vec3
		turned bool
		first  int
	}{
		{"a mesh at the origin", func() *viewport3d.Mesh { return scenetest.Box(1, 1, 1) }, vecmath.Vec3{}, false, 0},
		{"a range in the middle", func() *viewport3d.Mesh { return scenetest.Box(1, 1, 1) }, vecmath.Vec3{}, false, 3},
		{"the origin of the options", func() *viewport3d.Mesh { return scenetest.Box(1, 1, 1) }, scenetest.FarOrigin, false, 2},
		{"a mesh of an origin of its own, turned", shifted, vecmath.Vec3{X: 10}, true, 1},
	}
	const n = 10
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			positions := make([]vecmath.Vec3, 5)
			for k := range positions {
				positions[k] = tt.origin.Add(vecmath.Vec3{X: float64(k) * 0.5, Y: -float64(k), Z: 0.25})
			}
			make := func() *viewport3d.Instances {
				in := viewport3d.NewInstances(tt.mesh(), viewport3d.NewPhongMaterial(), n, viewport3d.InstancesOpts{Origin: tt.origin})
				if tt.turned {
					for i := 0; i < n; i++ {
						in.SetTransform(i, vecmath.NewMat4TRS(vecmath.Vec3{}, vecmath.NewQuatAxisAngle(vecmath.Vec3Z, float64(i)), vecmath.Vec3{X: 2, Y: 2, Z: 2}))
					}
				}
				return in
			}
			one, many := make(), make()
			for k, p := range positions {
				one.SetPosition(tt.first+k, p)
			}
			many.SetPositions(tt.first, positions)
			a, b := firstMatrices(t, one, n), firstMatrices(t, many, n)
			for i := range a {
				if a[i] != b[i] {
					t.Fatalf("byte %d (copy %d) differs: %v and %v", i, i/64, a[i], b[i])
				}
			}
			// A frame after the copies of the range moved again uploads that range.
			rig := matricesRig(t, many)
			rig.redraw()
			still := rig.bytesWritten()
			many.SetPositions(tt.first, positions)
			rig.redraw()
			if got := rig.bytesWritten(); got != still+len(positions)*64 {
				t.Errorf("the frame after the moves wrote %d bytes, a still one %d: want the matrices of the %d copies more", got, still, len(positions))
			}
		})
	}
}

// matricesRig draws the instances alone.
func matricesRig(t *testing.T, in *viewport3d.Instances) *drawRig {
	t.Helper()
	scene := viewport3d.NewScene()
	scene.AddInstances(in)
	return newDrawRig(t, false, scene, frontCamera())
}

// firstMatrices draws the instances and returns the matrices of their first upload.
func firstMatrices(t *testing.T, in *viewport3d.Instances, n int) []byte {
	t.Helper()
	rig := matricesRig(t, in)
	for _, w := range rig.rec.Device().Writes {
		if len(w.Data) == n*64 {
			return w.Data
		}
	}
	t.Fatal("the matrices were not written")
	return nil
}
