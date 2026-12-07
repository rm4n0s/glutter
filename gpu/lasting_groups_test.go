package gpu_test

import (
	"testing"

	"github.com/rm4n0s/glutter/gpu"
)

// TestABindGroupKeepsItsGroupsOnADeviceWhoseGroupsLast: on a device whose bind groups outlast their frame (WebGPU, WebGL 2), a
// bind group makes its explicit group for a pipeline once, not in each submission, and again for a pipeline made after the one
// it was made for was released; elsewhere (Vulkan) it makes it in each submission (step 73.5).
func TestABindGroupKeepsItsGroupsOnADeviceWhoseGroupsLast(t *testing.T) {
	tests := []struct {
		name    string
		lasting bool
		// release releases the pipeline before the second submission, which draws with a new one.
		release bool
		want    int // the explicit groups the second submission makes
	}{
		{"a device whose groups last", true, false, 0},
		{"a device whose groups last, a new pipeline", true, true, 2},
		{"a device whose groups are of a frame", false, false, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := newTester(t)
			ts.GPUDevice().Device().Supported.LastingBindGroups = tt.lasting
			s := newSceneOn(t, finishHarness(t, ts))
			draw := func() {
				enc := s.h.d.NewCommandEncoder()
				p := s.pass(enc)
				p.Draw(3, 1, 0, 0)
				p.End()
				if err := s.submit(enc); err != nil {
					t.Fatal(err)
				}
			}
			draw()
			if tt.release {
				s.pipe.Release()
				s.pipe = must(s.h.d.NewRenderPipeline(s.h.pipelineDesc(s.h.module(), func(p *gpu.RenderPipelineDesc) { p.Label = "another" })))
			}
			s.h.rec.Reset()
			draw()
			if got := countOps(s.h.rec.Ops(), "NewBindGroup"); got != tt.want {
				t.Errorf("the second submission made %d groups, want %d (%v)", got, tt.want, s.h.rec.Ops())
			}
		})
	}
}
