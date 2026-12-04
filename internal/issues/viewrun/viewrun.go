// Package viewrun runs the reproduction of the issue "viewport3d.View stops drawing when Children goes
// from none to one (or back)" (internal/issues, ViewChildrenName; step 68.1) in an app: a 3D view whose
// overlays and navigation change one after the other, with a pick after each change. The app of the
// Linux display test, of the Wine test and of the emulator test (examples/dev/viewchildren) and the page
// apps of the browser tests (gpuwebtest, glwebtest) share it, so that each platform runs the same steps.
//
// It is plain Go with no OS tags and does not import testing: apps link it.
package viewrun

import (
	"context"
	"sync"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/gpu"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/vecmath"
	"github.com/rm4n0s/glutter/viewport3d"
	"github.com/rm4n0s/glutter/widgets"
)

// settle is the time that the view is given to draw what changed before the pick.
const settle = 300 * time.Millisecond

// Runner is the reproduction in one app. Widget is its view.
type Runner struct {
	scene  *viewport3d.Scene
	camera *viewport3d.Camera
	ctl    *viewport3d.ViewController

	ready chan struct{}
	mu    sync.Mutex
	state *probeState
}

// New makes a runner, with a scene that has a plate in front of the camera.
func New() (*Runner, error) {
	plate, err := viewport3d.NewMesh(viewport3d.MeshData{
		Positions: []float32{-2, -2, 0, 2, -2, 0, 2, 2, 0, -2, 2, 0},
		Indices16: []uint16{0, 1, 2, 0, 2, 3},
	})
	if err != nil {
		return nil, err
	}
	r := &Runner{scene: viewport3d.NewScene(), camera: viewport3d.NewCamera(), ctl: viewport3d.NewViewController(), ready: make(chan struct{})}
	r.scene.Add(viewport3d.NewItem(plate, viewport3d.NewPhongMaterial()))
	return r, nil
}

// Widget returns the view of the reproduction; it fills the room it is given.
func (r *Runner) Widget() widgets.Widget {
	return &probe{StatefulWidget: widgets.NewStatefulWidgetBase(), r: r}
}

// Run runs the steps and returns the report: platform is the report's. It waits for the app to be built
// and for its GPU device, at most wait, and as long for the answer of each pick. It must not be called
// on the UI thread.
func (r *Runner) Run(ctx context.Context, platform string, wait time.Duration) issues.ViewChildrenReport {
	rep := issues.ViewChildrenReport{Platform: platform}
	select {
	case <-r.ready:
	case <-ctx.Done():
		return rep
	}
	r.mu.Lock()
	s := r.state
	r.mu.Unlock()
	rep.Device = r.device(ctx, s.binding, wait)
	for _, c := range issues.ViewChildrenSteps() {
		s.SetState(func() { s.config = c })
		if !pause(ctx, settle) {
			return rep
		}
		rep.Steps = append(rep.Steps, issues.ViewChildrenStep{Name: c.Name, Pick: r.pick(ctx, s.binding, wait)})
	}
	return rep
}

// device waits for the GPU device of the app, which the renderer opens at the first frame, and
// describes it.
func (r *Runner) device(ctx context.Context, b *widgets.WidgetsBinding, wait time.Duration) string {
	for end := time.Now().Add(wait); time.Now().Before(end); {
		got := make(chan string, 1)
		b.Post(func() {
			if d, err := gpu.DeviceOfBinding(b); err == nil {
				got <- d.Description()
				return
			}
			got <- ""
		})
		select {
		case name := <-got:
			if name != "" {
				return name
			}
		case <-ctx.Done():
			return ""
		}
		if !pause(ctx, 50*time.Millisecond) {
			return ""
		}
	}
	return ""
}

// pick picks the middle of the plate and returns the word of the answer.
func (r *Runner) pick(ctx context.Context, b *widgets.WidgetsBinding, wait time.Duration) string {
	answer := make(chan string, 1)
	b.Post(func() {
		at, _ := r.camera.Project(vecmath.Vec3{})
		r.ctl.Pick(at, func(res viewport3d.PickResult, err error) {
			switch appErr, ok := errors.FromError(err); {
			case ok:
				answer <- appErr.Tag
			case res.Hit:
				answer <- issues.ViewChildrenHit
			default:
				answer <- issues.ViewChildrenMiss
			}
		})
	})
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case word := <-answer:
		return word
	case <-timer.C:
	case <-ctx.Done():
	}
	return issues.ViewChildrenSilent
}

// pause waits; it says whether ctx is still alive.
func pause(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

type probe struct {
	widgets.StatefulWidget
	r *Runner
}

func (w *probe) CreateState() widgets.State { return &probeState{} }

type probeState struct {
	widgets.StateOf[*probe]
	binding *widgets.WidgetsBinding
	config  issues.ViewChildrenConfig
}

func (s *probeState) InitState() {
	s.binding = widgets.WidgetsBindingOf(s.Context())
	r := s.Widget().r
	r.mu.Lock()
	first := r.state == nil
	r.state = s
	r.mu.Unlock()
	if first {
		close(r.ready)
	}
}

func (s *probeState) Build(widgets.BuildContext) widgets.Widget {
	r, c := s.Widget().r, s.config
	o := viewport3d.ViewOpts{Controller: r.ctl, NoNavigation: c.NoNavigation}
	for range c.Children {
		o.Children = append(o.Children, viewport3d.NewAnchored(vecmath.Vec3{X: 1, Y: 1}, widgets.NewSizedBox(nil)))
	}
	if c.Axes {
		o.Axes = &viewport3d.AxesOpts{}
	}
	if c.Cube {
		o.ViewCube = &viewport3d.ViewCubeOpts{}
	}
	return viewport3d.NewView(r.scene, r.camera, o)
}
