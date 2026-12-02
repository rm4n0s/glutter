package gles

import (
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// This file is the GPUDevice of a Renderer (RendererOpts.GPUDevice, SPEC §27.13): opened at the first frame over
// the renderer's context, polled at each frame, lost with the context and opened again after its restoration,
// and closed with the renderer.

// GPUDeviceState says whether the renderer has a GPUDevice: HostPending before the first frame (and between a
// lost context and the frame after its restoration), HostReady while it has one, and HostUnavailable when
// RendererOpts.GPUDevice is off or the context has no float color targets.
//
// Flutter: no counterpart
func (r *Renderer) GPUDeviceState() explicit.HostState {
	switch {
	case !r.wantDevice || r.noDevice:
		return explicit.HostUnavailable
	case r.gpuDev != nil:
		return explicit.HostReady
	}
	return explicit.HostPending
}

// openDevice opens the GPUDevice when the renderer wants one and has none, and tells OnDevice. A context without
// EXT_color_buffer_float never has one: it is logged once. The other errors of NewGPUDevice are returned.
func (r *Renderer) openDevice() error {
	if !r.wantDevice || r.noDevice || r.gpuDev != nil {
		return nil
	}
	d, err := NewGPUDevice(r.ctx, GPUDeviceOpts{Log: r.log, Soon: r.soon})
	if err != nil {
		if appErr, ok := errors.FromError(err); ok && appErr.Tag == tagGLDeviceExtensionMissing {
			r.noDevice = true
			r.log.Info("no GPU device: the WebGL 2 context has no EXT_color_buffer_float")
			return nil
		}
		return err
	}
	r.gpuDev = d
	if r.onDevice != nil {
		r.onDevice(explicit.DeviceEvent{Kind: explicit.DeviceOpened, Device: d})
	}
	return nil
}

// loseDevice marks the GPUDevice lost with the context (GPUDevice.Lose), tells OnDevice before anything is made
// again, and forgets it; the frame after the context's restoration opens another. It does nothing without one.
func (r *Renderer) loseDevice() {
	if r.gpuDev == nil {
		return
	}
	err := errors.New(tagWebGLContextLost, "the WebGL context was lost, and every GL object of the GPU device with it")
	r.gpuDev.Lose(err)
	r.releaseDevice(explicit.DeviceLost, err)
}

// releaseDevice tells OnDevice of the end of the GPUDevice (kind and err are the event's), drops its textures from
// the registry and closes it. It does nothing without one.
func (r *Renderer) releaseDevice(kind explicit.DeviceEventKind, err error) {
	d := r.gpuDev
	if d == nil {
		return
	}
	r.gpuDev = nil
	if r.onDevice != nil {
		r.onDevice(explicit.DeviceEvent{Kind: kind, Device: d, Err: err})
	}
	if r.textures != nil {
		r.textures.DropDevice(d)
	}
	_ = d.Close() // Close fails with nothing: what waits gets GLDeviceClosed or GPUDeviceLost
}

// textureVersion is the version of a registered texture, for the damage tracker: a texture layer is redrawn when
// its texture has a new frame.
func (r *Renderer) textureVersion(id int64) uint64 {
	if r.textures == nil {
		return 0
	}
	return r.textures.Version(id)
}
