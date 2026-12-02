//go:build glutter_display

package gles_test

import (
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/gles"
	"github.com/rm4n0s/glutter/internal/gpu/gles/resourcetest"
)

// TestDisplayGPUDeviceResources runs the check of TestBrowserGPUDeviceResources on the machine's
// OpenGL ES 3 driver (Mesa): the GPU device of step 67.3 makes and fills a texture of every format and
// kind, a buffer of every usage and a sampler with no GL error.
func TestDisplayGPUDeviceResources(t *testing.T) {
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
		f, l := d.Features(), d.Limits()
		res := resourcetest.Run(d)
		t.Logf("%s; %d resources; 4 samples: %v; features %+v; texture size %d, uniform binding %d", c.Device().Caps().Renderer, res.Made, res.Multisampled, f, l.MaxTextureSize, l.MaxUniformBindingSize)
		for _, e := range res.Failed {
			t.Errorf("not made: %s", e)
		}
		for _, e := range res.GLErrors {
			t.Errorf("%s", e)
		}
		if !f.Compatibility || f.Compute || f.StorageBuffers || f.IndirectDraw {
			t.Errorf("features = %+v, want a compatibility device", f)
		}
		if l.MaxTextureSize < 2048 {
			t.Errorf("MaxTextureSize = %d, want at least 2048", l.MaxTextureSize)
		}
		if want := resourcetest.Expected + len(res.Multisampled); res.Made != want {
			t.Errorf("%d resources made, want %d", res.Made, want)
		}
		return nil
	})
}
