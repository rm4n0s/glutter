package viewport3d_test

import (
	"testing"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/scenetest"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
	. "github.com/rm4n0s/glutter/widgets"
)

// A view whose overlays or navigation come or go keeps its gpu.View, so its renderer keeps the device and its controller the view.
// Before step 68.1 the view stopped drawing when its first child came or its last one went: the gpu.View was made again in another
// place of the tree, and the old one, disposed after the new one had started, took the device away from the renderer they share.
func TestAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
	children := func(n int) func(*viewport3d.ViewOpts) {
		return func(o *viewport3d.ViewOpts) {
			for range n {
				o.Children = append(o.Children, viewport3d.NewAnchored(vecmath.Vec3{}, NewSizedBox(nil)))
			}
		}
	}
	none := children(0)
	axes := func(o *viewport3d.ViewOpts) { o.Axes = &viewport3d.AxesOpts{} }
	cube := func(o *viewport3d.ViewOpts) { o.ViewCube = &viewport3d.ViewCubeOpts{} }
	still := func(o *viewport3d.ViewOpts) { o.NoNavigation = true }
	tests := []struct {
		name          string
		before, after func(*viewport3d.ViewOpts)
	}{
		{"none to one child", none, children(1)},
		{"one child to none", children(1), none},
		{"one child to two", children(1), children(2)},
		{"the axes come", none, axes},
		{"the axes go", axes, none},
		{"the view cube comes", none, cube},
		{"the view cube goes", cube, none},
		{"the navigation goes", none, still},
		{"the navigation comes", still, none},
	}
	eachDevice(t, func(t *testing.T, compat bool) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				scene := viewport3d.NewScene()
				scene.Add(viewport3d.NewItem(scenetest.Box(1, 1, 1), viewport3d.NewPhongMaterial()))
				camera, ctl := viewport3d.NewCamera(), viewport3d.NewViewController()
				view := func(set func(*viewport3d.ViewOpts)) Widget {
					// Not Continuous: the view draws only when its controller asks for it.
					o := viewport3d.ViewOpts{Controller: ctl}
					set(&o)
					return NewDirectionality(ui.TextDirectionLTR, NewCenter(NewSizedBox(viewport3d.NewView(scene, camera, o),
						SizedBoxOpts{Width: foundation.Some(200.0), Height: foundation.Some(100.0)})))
				}
				ts := newGPUTester(t, compat, gluttertest.Opts{})
				rec := ts.GPUDevice()
				check := func(when string) {
					t.Helper()
					ts.Pump(frame)
					ts.Pump(frame)
					rec.Reset()
					ctl.MarkNeedsPaint()
					ts.Pump(frame)
					if n := countCalls(rec.Calls(), "BeginRenderPass"); n != 1 {
						t.Errorf("%s: a frame that the controller asked for made %d passes, want 1", when, n)
					}
					answered := false
					ctl.Pick(ui.Offset{Dx: 100, Dy: 50}, func(_ viewport3d.PickResult, err error) {
						answered = true
						if err != nil {
							t.Errorf("%s: the pick failed: %v", when, err)
						}
					})
					ts.Pump(frame)
					rec.CompleteReads()
					ts.Pump(frame)
					if !answered {
						t.Errorf("%s: the pick was not answered", when)
					}
				}
				ts.PumpWidget(view(tt.before))
				check("before")
				ts.PumpWidget(view(tt.after))
				check("after")
				ts.PumpWidget(view(tt.before))
				check("back")
			})
		}
	})
}

// A drag that turns the camera goes on when the first child comes while the button is down (a label that shows what is dragged):
// the navigation keeps its state.
func TestADragGoesOnWhenTheFirstChildComes(t *testing.T) {
	scene, camera := viewport3d.NewScene(), viewport3d.NewCamera()
	view := func(children ...Widget) Widget {
		return NewDirectionality(ui.TextDirectionLTR, viewport3d.NewView(scene, camera, viewport3d.ViewOpts{Children: children}))
	}
	ts := newGPUTester(t, false, gluttertest.Opts{})
	ts.PumpWidget(view())
	g := ts.StartGesture(ui.Offset{Dx: 100, Dy: 100})
	g.MoveBy(ui.Offset{Dx: 60})
	ts.Pump(frame)
	ts.PumpWidget(view(NewIgnorePointer(NewSizedBox(nil))))
	eye := camera.Eye()
	g.MoveBy(ui.Offset{Dx: 60})
	ts.Pump(frame)
	if camera.Eye() == eye {
		t.Error("the drag ended when the first child came")
	}
	g.Up()
}
