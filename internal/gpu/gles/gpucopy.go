package gles

import (
	"image"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// The copies of the encoder and its reads of buffers are step 67.5's. Until then each records
// GLDeviceNotImplemented, which Submit returns, and a read of a buffer gets it through done.

// CopyTexture implements explicit.Encoder.
func (e *gpuEncoder) CopyTexture(src explicit.Texture, _ image.Rectangle, dst explicit.Texture, _ image.Point) {
	e.d.texture(src)
	e.d.texture(dst)
	// TODO(step 67.5): copyTexSubImage2D from a framebuffer of the source.
	if e.err == nil {
		e.err = errors.New(tagGLDeviceNotImplemented, "the GL device has no copies yet", "call", "CopyTexture")
	}
}

// CopyBuffer implements explicit.Encoder.
func (e *gpuEncoder) CopyBuffer(src explicit.Buffer, srcOffset int, dst explicit.Buffer, dstOffset, size int) {
	e.d.limits.CheckCopyBuffer(src, srcOffset, dst, dstOffset, size)
	// TODO(step 67.5): copyBufferSubData.
	if e.err == nil {
		e.err = errors.New(tagGLDeviceNotImplemented, "the GL device has no copies yet", "call", "CopyBuffer")
	}
}

// CopyBufferToTexture implements explicit.Encoder.
func (e *gpuEncoder) CopyBufferToTexture(src explicit.Buffer, layout explicit.BufferLayout, dst explicit.Texture, region explicit.TextureRegion) {
	e.d.limits.CheckBufferTexture(src, layout, e.d.texture(dst).desc, region, true)
	// TODO(step 67.5): texSubImage from a pixel unpack buffer.
	if e.err == nil {
		e.err = errors.New(tagGLDeviceNotImplemented, "the GL device has no copies yet", "call", "CopyBufferToTexture")
	}
}

// CopyTextureToBuffer implements explicit.Encoder.
func (e *gpuEncoder) CopyTextureToBuffer(src explicit.Texture, region explicit.TextureRegion, dst explicit.Buffer, layout explicit.BufferLayout) {
	e.d.limits.CheckBufferTexture(dst, layout, e.d.texture(src).desc, region, false)
	// TODO(step 67.5): readPixels into a pixel pack buffer behind a fence.
	if e.err == nil {
		e.err = errors.New(tagGLDeviceNotImplemented, "the GL device has no copies yet", "call", "CopyTextureToBuffer")
	}
}

// ReadBuffer implements explicit.Encoder.
func (e *gpuEncoder) ReadBuffer(src explicit.Buffer, offset, size int, done func([]byte, error)) {
	e.d.limits.CheckReadBuffer(src, offset, size)
	// TODO(step 67.5): the bytes behind a fence.
	err := errors.New(tagGLDeviceNotImplemented, "the GL device has no reads of buffers yet", "call", "ReadBuffer")
	e.done = append(e.done, func() { done(nil, err) })
}

// ResolveQuerySet implements explicit.Encoder: the device has no query sets (NewQuerySet fails), so
// there is nothing to resolve.
func (e *gpuEncoder) ResolveQuerySet(explicit.QuerySet, int, int, explicit.Buffer, int) {}

// BeginComputePass implements explicit.Encoder: WebGL 2 has no compute, and package gpu refuses a compute
// pass on the device (SPEC §27.13), so the pass does nothing.
func (e *gpuEncoder) BeginComputePass(explicit.ComputePassDesc) explicit.ComputePass {
	return noComputePass{}
}

// noComputePass is the compute pass of a device without compute: every call does nothing.
type noComputePass struct{}

// SetPipeline implements explicit.ComputePass.
func (noComputePass) SetPipeline(explicit.ComputePipeline) {}

// SetBindGroup implements explicit.ComputePass.
func (noComputePass) SetBindGroup(int, explicit.BindGroup, ...uint32) {}

// Dispatch implements explicit.ComputePass.
func (noComputePass) Dispatch(int, int, int) {}

// DispatchIndirect implements explicit.ComputePass.
func (noComputePass) DispatchIndirect(explicit.Buffer, int) {}

// End implements explicit.ComputePass.
func (noComputePass) End() {}
