//go:build glutter_display

package gles_test

import (
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/devicetest"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
)

// TestDisplayGPUDeviceScenes runs the scenes that every backend runs (SPEC §27.12) on the GPU device over
// the machine's OpenGL ES 3 driver (Mesa), as TestBrowserGPUDeviceScenes does in the browsers: every scene
// passes or is skipped by a feature the device has not. The reads wait for their fences: Settle polls.
//
// The scenes run with devicetest's Collector, on the goroutine (and so the thread) whose EGL context is
// current: a subtest of testing runs on a goroutine of its own. The results are reported afterwards.
func TestDisplayGPUDeviceScenes(t *testing.T) {
	var results []devicetest.Result
	gles.OnDisplay(t, func(h gpu.SurfaceHandle, _, _ int) error {
		c, s, err := gles.Open(h)
		if err != nil {
			return err
		}
		defer c.Close()
		defer s.Destroy()
		d, err := gles.NewGPUDevice(c, gles.GPUDeviceOpts{CheckErrors: true})
		if err != nil {
			return err
		}
		defer func() { _ = d.Close() }()
		t.Logf("%s", c.Device().Caps().Renderer)
		col, all := devicetest.NewCollector()
		devicetest.Run(col, &devicetest.Env{Dev: d, Pixels: true, Settle: func() { time.Sleep(100 * time.Microsecond); d.Poll() }})
		results = all()
		return nil
	})
	if len(results) < 20 {
		t.Errorf("%d parts of scenes ran, want every one", len(results))
	}
	var skipped []string
	for _, r := range results {
		t.Run(r.Name, func(t *testing.T) {
			if r.Skipped != "" {
				skipped = append(skipped, r.Name+" ("+r.Skipped+")")
				t.Skip(r.Skipped)
			}
			for _, f := range r.Failures {
				t.Error(f)
			}
		})
	}
	t.Logf("skipped: %s", strings.Join(skipped, "; "))
}
