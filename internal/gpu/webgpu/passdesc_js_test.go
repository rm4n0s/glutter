package webgpu

import (
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// TestTheDescriptorOfAPassIsKeptByItsAttachments: two passes with the same attachments and operations have one key, another
// clear value or attachment another one, and a pass that names the swapchain's texture or timestamps is not kept (step 73.5).
func TestTheDescriptorOfAPassIsKeptByItsAttachments(t *testing.T) {
	color, resolve, depth, swap := &texture{}, &texture{}, &texture{}, &texture{external: true}
	base := func() explicit.PassDesc {
		return explicit.PassDesc{
			Color: []explicit.ColorAttachment{{Target: color, Resolve: resolve, Clear: [4]float64{0.1, 0.2, 0.3, 1}}},
			Depth: &explicit.DepthAttachment{Target: depth, ClearDepth: 1},
		}
	}
	tests := []struct {
		name   string
		change func(*explicit.PassDesc)
		kept   bool
		same   bool
	}{
		{"the same", func(*explicit.PassDesc) {}, true, true},
		{"another clear color", func(d *explicit.PassDesc) { d.Color[0].Clear[0] = 0.5 }, true, false},
		{"loaded", func(d *explicit.PassDesc) { d.Color[0].Load = explicit.LoadLoad }, true, false},
		{"no resolve", func(d *explicit.PassDesc) { d.Color[0].Resolve = nil }, true, false},
		{"no depth", func(d *explicit.PassDesc) { d.Depth = nil }, true, false},
		{"another clear depth", func(d *explicit.PassDesc) { d.Depth.ClearDepth = 0 }, true, false},
		{"the swapchain's texture", func(d *explicit.PassDesc) { d.Color[0].Target = swap }, false, false},
		{"timestamps", func(d *explicit.PassDesc) { d.Timestamps = &explicit.PassTimestamps{Begin: 0, End: 1} }, false, false},
	}
	first, ok := makePassKey(base())
	if !ok {
		t.Fatal("the plain pass is not kept")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := base()
			tt.change(&d)
			k, ok := makePassKey(d)
			if ok != tt.kept {
				t.Fatalf("kept: %v, want %v", ok, tt.kept)
			}
			if ok && (k == first) != tt.same {
				t.Errorf("the key is the first's: %v, want %v", k == first, tt.same)
			}
		})
	}
	for _, tex := range []*texture{color, resolve, depth} {
		if !first.uses(tex) {
			t.Errorf("the key does not name one of its attachments")
		}
	}
	if first.uses(&texture{}) {
		t.Error("the key names a texture that is not an attachment")
	}
}
