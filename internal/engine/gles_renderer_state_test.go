//go:build linux || js

package engine

import (
	"log/slog"
	"testing"

	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/explicit/fakedevice"
)

// statedRenderer is a renderer of a test that says the state of its device, as the gles renderer does.
type statedRenderer struct {
	fakeRenderer
	state explicit.HostState
}

func (r *statedRenderer) DeviceState() explicit.HostState { return r.state }

// TestTheHostStateFollowsTheRenderer: package gpu sees a device on WebGL 2 (SPEC §27.13), none on OpenGL ES, on a
// WebGL 2 context without float color targets or on the software renderer, and the explicit renderers' as before.
func TestTheHostStateFollowsTheRenderer(t *testing.T) {
	dev := fakedevice.New()
	opened := []explicit.DeviceEvent{{Kind: explicit.DeviceOpened, Device: dev}}
	tests := []struct {
		name   string
		cur    renderer
		picked string
		events []explicit.DeviceEvent
		want   explicit.HostState
	}{
		{"gles", &glesRenderer{name: "gles"}, "gles", nil, explicit.HostUnavailable},
		{"webgl before its first frame", &glesRenderer{name: "webgl"}, "webgl", nil, explicit.HostPending},
		{"webgl that opened its device", &glesRenderer{name: "webgl"}, "webgl", opened, explicit.HostReady},
		{"webgl without float color targets", &statedRenderer{state: explicit.HostUnavailable}, "webgl", nil, explicit.HostUnavailable},
		{"webgl after its context was lost", &statedRenderer{state: explicit.HostPending}, "webgl",
			[]explicit.DeviceEvent{opened[0], {Kind: explicit.DeviceLost, Device: dev}}, explicit.HostPending},
		{"vulkan before its first frame", &fakeRenderer{}, "vulkan", nil, explicit.HostPending},
		{"vulkan", &fakeRenderer{}, "vulkan", opened, explicit.HostReady},
		{"soft", &fakeRenderer{}, "soft", nil, explicit.HostUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &handler{log: slog.New(slog.DiscardHandler), r: &chooser{cur: tt.cur, name: tt.picked}}
			h.gpu.renderer, h.gpu.state = h.chosenRenderer, h.rendererDeviceState
			for _, e := range tt.events {
				h.gpu.notify(e)
			}
			if _, state := h.GPUDevice(); state != tt.want {
				t.Errorf("state = %v, want %v", state, tt.want)
			}
		})
	}
}
