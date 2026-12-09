package engine

import (
	"image"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/platform/fake"
	"github.com/rm4n0s/glutter/ui"
)

// waitingRenderer is a fake renderer whose first frames wait for its device, as the web's WebGPU renderer does while
// the browser gives its first device (step 83.3): each draw takes the next error of errs (GPUDevicePending, a
// failure, or nil for a frame that is presented), and draws like a fakeRenderer once errs is used up.
type waitingRenderer struct {
	*namedRenderer
	errs []error
}

func (r *waitingRenderer) Draw(h gpu.SurfaceHandle, w, ht int, scene *ui.Scene, capture bool) (*image.RGBA, error) {
	img, err := r.namedRenderer.Draw(h, w, ht, scene, capture)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.errs) > 0 {
		next := r.errs[0]
		r.errs = r.errs[1:]
		return nil, next
	}
	return img, err
}

func (r *waitingRenderer) drawn() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

// pendingDevice is the error of a frame whose renderer's device is still coming.
func pendingDevice() error {
	return errors.New(explicit.GPUDevicePending, "the device is still coming")
}

// madeRenderers are the waiting renderers that a candidate made, which the engine's goroutine makes while a test
// reads them.
type madeRenderers struct {
	mu   sync.Mutex
	list []*waitingRenderer
}

// all returns the renderers made so far.
func (m *madeRenderers) all() []*waitingRenderer {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]*waitingRenderer(nil), m.list...)
}

// waitingCandidates are fakeCandidates whose first candidate, a, gives the errors of errs to its frames.
func waitingCandidates(errs ...error) ([]rendererCandidate, *madeRenderers, *[]*namedRenderer) {
	cands, made := fakeCandidates()
	waiting := &madeRenderers{}
	cands[0].New = func(*Config, *slog.Logger) renderer {
		r := &waitingRenderer{namedRenderer: &namedRenderer{fakeRenderer: &fakeRenderer{}, name: "a: device of " + fakeNames["a"]},
			errs: append([]error(nil), errs...)}
		waiting.mu.Lock()
		waiting.list = append(waiting.list, r)
		waiting.mu.Unlock()
		return r
	}
	return cands, waiting, made
}

// TestChooserKeepsARendererWhoseDeviceIsComing: a candidate whose first frame waits for its device is kept on trial,
// neither chosen nor closed, and the next frame tries the same renderer; it is chosen when a frame is presented, and
// given up for the next candidate, on a new surface, when its device does not come. A renderer asked for by name
// returns the failure.
func TestChooserKeepsARendererWhoseDeviceIsComing(t *testing.T) {
	handle := gpu.SurfaceHandle{Kind: gpu.SurfaceKindFake, Window: 3}
	tests := []struct {
		name  string
		want  string // "" for auto
		errs  []error
		draws int
		// wantErrs are what the chooser's draws give: "pending", "" or a tag.
		wantErrs  []string
		wantMade  string // the renderers made after a, in order
		wantRenew int
		wantClose int // how many times a was closed
		wantName  string
	}{
		{name: "the device comes", errs: []error{pendingDevice(), pendingDevice()}, draws: 3,
			wantErrs: []string{"pending", "pending", ""}, wantName: "a: device of vulkan"},
		{name: "the device fails", errs: []error{pendingDevice(), errors.New(tagNoDevice, "the device did not come")}, draws: 2,
			wantErrs: []string{"pending", ""}, wantMade: "b", wantRenew: 1, wantClose: 1, wantName: "b: device of gles"},
		{name: "asked for by name", want: "vulkan", errs: []error{pendingDevice(), errors.New(tagNoDevice, "the device did not come")}, draws: 2,
			wantErrs: []string{"pending", tagNoDevice}, wantClose: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cands, waiting, made := waitingCandidates(tt.errs...)
			renewed := 0
			cfg := &Config{renewSurface: func(gpu.SurfaceHandle) { renewed++ }}
			log, _ := recordingLog()
			c, err := newChooser(cfg, log, tt.want, cands)
			if err != nil {
				t.Fatal(err)
			}
			for i := range tt.draws {
				_, err := c.Draw(handle, 10, 10, nil, false)
				var got string
				switch appErr, ok := errors.FromError(err); {
				case explicit.IsDevicePending(err):
					got = "pending"
				case ok:
					got = appErr.Tag
				case err != nil:
					got = err.Error()
				}
				if got != tt.wantErrs[i] {
					t.Errorf("draw %d gave %q (%v), want %q", i, got, err, tt.wantErrs[i])
				}
				if i == 0 && c.Describe() != "" {
					t.Errorf("a renderer was chosen while its device was coming: %q", c.Describe())
				}
			}
			if n := len(waiting.all()); n != 1 {
				t.Fatalf("a was made %d times, want once", n)
			}
			var others string
			for _, r := range *made {
				others += r.name[:1]
			}
			if others != tt.wantMade {
				t.Errorf("made %q after a, want %q", others, tt.wantMade)
			}
			if renewed != tt.wantRenew {
				t.Errorf("the surface was renewed %d times, want %d", renewed, tt.wantRenew)
			}
			if a := waiting.all()[0]; a.closed != tt.wantClose || a.drawn() != min(tt.draws, len(tt.errs)+1) {
				t.Errorf("a was closed %d times and drew %d frames, want %d and %d", a.closed, a.drawn(), tt.wantClose, min(tt.draws, len(tt.errs)+1))
			}
			if got := c.Describe(); got != tt.wantName {
				t.Errorf("the renderer is %q, want %q", got, tt.wantName)
			}
		})
	}
}

// TestChooserReleasesAndClosesTheRendererOnTrial: the renderer whose device is coming gets the surfaces that go and is
// closed with the chooser.
func TestChooserReleasesAndClosesTheRendererOnTrial(t *testing.T) {
	handle := gpu.SurfaceHandle{Kind: gpu.SurfaceKindFake, Window: 4}
	cands, waiting, _ := waitingCandidates(pendingDevice())
	log, _ := recordingLog()
	c, err := newChooser(&Config{}, log, "", cands)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Draw(handle, 10, 10, nil, false); !explicit.IsDevicePending(err) {
		t.Fatalf("the first draw gave %v, want GPUDevicePending", err)
	}
	c.Release(handle)
	c.Close()
	a := waiting.all()[0]
	if len(a.released) != 1 || a.released[0] != handle || a.closed != 1 {
		t.Errorf("the renderer on trial was released %v and closed %d times, want %v once", a.released, a.closed, handle)
	}
}

// TestRunWaitsForTheDeviceOfTheFirstFrame: a first frame whose renderer's device is still coming draws nothing, fails
// nothing and is not the first frame of the log; the frame that the device's arrival asks for is.
func TestRunWaitsForTheDeviceOfTheFirstFrame(t *testing.T) {
	h := newHarness(t, map[string]string{FrameStatsEnv: "1"})
	cands, waiting, _ := waitingCandidates(pendingDevice())
	h.cfg.newRenderer = nil
	h.cfg.candidates = func() []rendererCandidate { return cands }
	log, buf := recordingLog()
	h.cfg.Logger = log
	h.c.Inject(metrics(10, 10))
	h.c.Inject(fake.FrameEvent{View: 0, FrameTime: time.Millisecond})
	done := h.run(t)
	waitFor(t, func() bool { w := waiting.all(); return len(w) == 1 && w[0].drawn() == 1 })
	waitFor(t, func() bool { return strings.Contains(buf.String(), "first frame waits for the GPU device") })
	if strings.Contains(buf.String(), "first frame presented") || strings.Contains(buf.String(), "renderer chosen") {
		t.Fatalf("a frame that waited for its device counted as the first frame:\n%s", buf)
	}
	h.c.Inject(fake.FrameEvent{View: 0, FrameTime: 2 * time.Millisecond})
	waitFor(t, func() bool { return strings.Contains(buf.String(), "first frame presented") })
	h.stopEngine(t)
	if err := result(t, done); err != nil {
		t.Fatalf("Run = %v, want no error", err)
	}
	if n := waiting.all()[0].drawn(); n != 2 {
		t.Errorf("the renderer drew %d frames, want 2", n)
	}
}

// tagNoDevice is the tag of the device that did not come, in the tests of this file.
const tagNoDevice = "NoDevice"
