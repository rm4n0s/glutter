package gles

import (
	"log/slog"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
)

// GPUDevice is the explicit.Device of the web's webgl renderer (SPEC §27.13): the device of package
// gpu over the WebGL 2 context that the 2D renderer draws with. It is written over glAPI, so it runs
// on any OpenGL ES 3.0 context (the display tests run it on Mesa).
//
// It shares the context with the 2D renderer, whose device (Device) caches the GL state it set: what
// the GPU device binds it unbinds again, and it tells the 2D device when it changed what that one
// caches.
//
// Step 67.3 made buffers, textures and samplers, step 67.4 pipelines, bind groups, passes and draws, and
// step 67.5 the copies, the reads without blocking and the loss of the context.
//
// Flutter: no counterpart
type GPUDevice struct {
	gl   glAPI
	dev  *Device // the 2D renderer's device, which caches GL state
	opts GPUDeviceOpts
	// owed is what the 2D renderer needs put back before it next uses the context (settle).
	owed     owedState
	limits   explicit.Limits
	features explicit.Features

	// defaultSampler is the sampler of a texture that a shader reads only with textureLoad (nearest,
	// clamped to the edge).
	defaultSampler uint32
	// The resources made and not destroyed, which Close deletes.
	buffers   map[*gpuBuffer]struct{}
	textures  map[*gpuTexture]struct{}
	samplers  map[*gpuSampler]struct{}
	pipelines map[*gpuPipeline]struct{}
	// programs are the GL programs of the pipelines, by shader and entry points (gpupipeline.go).
	programs map[programKey]*gpuProgram
	// fbos are the framebuffers of the passes, by attachments (gpupass.go).
	fbos map[fboKey]uint32
	// st is the GL state that the open encoder set (gpustate.go).
	st gpuState
	// open is the encoder between Begin and Submit; pending are the reads and the OnComplete functions
	// of the submissions behind their fences, in order, which Poll hands over (gpuread.go); polling
	// says that Poll is running.
	open    *gpuEncoder
	pending []pendingWork
	polling bool
	// swapped is reused for the BGRA pixels of an upload with the bytes swapped, and packed for the rows
	// of an upload that are not whole pixels apart.
	swapped, packed []byte
	closed          bool
	// lost says that the context was lost (Lose), and lostCause is the tag of the error that said so.
	lost      bool
	lostCause string
}

var _ explicit.Device = (*GPUDevice)(nil)

// GPUDeviceOpts are the options of NewGPUDevice.
//
// Flutter: no counterpart
type GPUDeviceOpts struct {
	// Log is where the device logs; slog.Default() when nil.
	Log *slog.Logger
	// CheckErrors makes the device call getError after each submission and log what it says. It is
	// slow on the web (getError waits for the GPU process), so the tests turn it on.
	CheckErrors bool
	// Soon runs fn on the UI thread a little later: the device asks it to call Poll while reads or
	// OnComplete functions wait for their fences. It may be nil: the owner then calls Poll (the 2D
	// renderer does at each frame).
	Soon func(fn func())
}

// NewGPUDevice makes the device over the context. It fails with GLDeviceExtensionMissing when the
// context has no EXT_color_buffer_float (float color targets, which the HDR target, the shadow map and
// the environment of viewport3d draw into), and with GLDeviceClosed for a context that is closed.
//
// Flutter: no counterpart
func NewGPUDevice(c *Context, opts GPUDeviceOpts) (*GPUDevice, error) {
	if c == nil || c.closed || c.gl == nil || c.dev == nil {
		return nil, errors.New(tagGLDeviceClosed, "the GL context is closed")
	}
	g := c.gl
	if !g.hasExtension(extColorBufferFloat) {
		return nil, errors.New(tagGLDeviceExtensionMissing, "the GL context has no float color targets", "extension", extColorBufferFloat)
	}
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	d := &GPUDevice{
		gl: g, dev: c.dev, opts: opts,
		limits: readGPULimits(g),
		features: explicit.Features{
			Float32Filterable: g.hasExtension(extTextureFloatLinear),
			IndependentBlend:  g.hasExtension(extDrawBuffersIndexed),
			Compatibility:     true,
			OrderedWrites:     true, // GL runs its commands in order, glBufferSubData among them
			LastingBindGroups: true, // a group is the resources it names
		},
		buffers:   map[*gpuBuffer]struct{}{},
		textures:  map[*gpuTexture]struct{}{},
		samplers:  map[*gpuSampler]struct{}{},
		pipelines: map[*gpuPipeline]struct{}{},
		programs:  map[programKey]*gpuProgram{},
		fbos:      map[fboKey]uint32{},
	}
	d.defaultSampler = d.makeSampler(explicit.SamplerDesc{})
	return d, nil
}

// readGPULimits returns WebGPU's default limits lowered to what the context reports: never more than
// the defaults, and the offset alignment of a uniform buffer the larger of the two (SPEC §27.13). The
// storage and compute limits are 0: WebGL 2 has neither. A value that the context does not report
// (0) leaves the default.
func readGPULimits(g glAPI) explicit.Limits {
	l := explicit.DefaultLimits()
	lower := func(v *int, names ...uint32) {
		for _, name := range names {
			if n := int(g.getInteger(name)); n > 0 && n < *v {
				*v = n
			}
		}
	}
	lower(&l.MaxTextureSize, glMaxTextureSize)
	lower(&l.MaxTextureSize3D, glMax3DTextureSize)
	lower(&l.MaxTextureArrayLayers, glMaxArrayTextureLayers)
	lower(&l.MaxColorAttachments, glMaxColorAttachments, glMaxDrawBuffers)
	lower(&l.MaxVertexAttributes, glMaxVertexAttribs)
	lower(&l.MaxUniformBindingSize, glMaxUniformBlockSize)
	lower(&l.MaxUniformBuffersPerStage, glMaxUniformBufferBindings, glMaxVertexUniformBlocks, glMaxFragmentUniformBlocks)
	lower(&l.MaxSampledTexturesPerStage, glMaxTextureImageUnits)
	lower(&l.MaxSamplersPerStage, glMaxTextureImageUnits)
	if a := int(g.getInteger(glUniformBufferOffsetAlignment)); a > l.UniformOffsetAlignment {
		l.UniformOffsetAlignment = a
	}
	l.MaxStorageBuffersPerStage, l.MaxStorageTexturesPerStage, l.MaxStorageBindingSize = 0, 0, 0
	l.MaxComputeInvocationsPerWorkgroup, l.MaxComputeWorkgroupSize, l.MaxComputeWorkgroupsPerDimension = 0, [3]int{}, 0
	return l
}

// Description names the backend and the GPU: "webgl: <renderer>".
//
// Flutter: no counterpart
func (d *GPUDevice) Description() string {
	if r := d.dev.caps.Renderer; r != "" {
		return "webgl: " + r
	}
	return "webgl"
}

// Limits implements explicit.Device.
func (d *GPUDevice) Limits() explicit.Limits { return d.limits }

// Features implements explicit.Device: no compute, storage buffers, indirect draws or timestamps;
// float32 filtering and independent blending where the context has their extensions; the rules of a
// compatibility device.
func (d *GPUDevice) Features() explicit.Features { return d.features }

// GLError returns what getError says: the first GL error since the last call, 0 for none. Tests call it
// after each call of the device.
//
// Flutter: no counterpart
func (d *GPUDevice) GLError() uint32 { return d.gl.getError() }

// usable returns GPUDeviceLost for a device whose context was lost, and GLDeviceClosed for a device that
// is closed.
func (d *GPUDevice) usable() error {
	if d.lost {
		return errors.New(explicit.TagGPUDeviceLost, "the WebGL context was lost", "cause", d.lostCause)
	}
	if d.closed {
		return errors.New(tagGLDeviceClosed, "the GL device is closed")
	}
	return nil
}

// gone reports whether the device makes no more GL calls: it is closed, or its context was lost.
func (d *GPUDevice) gone() bool { return d.closed || d.lost }

// Lose marks the device lost, because its context was: every call that makes something fails with
// GPUDeviceLost (metadata cause, the tag of err when it has one), the others do nothing, and the reads
// that wait get GPUDeviceLost at the next Poll. No GL object is deleted: they went with the context. The
// renderer calls it, and opens a new device on the restored context (SPEC §27.13, "Loss").
//
// Flutter: no counterpart
func (d *GPUDevice) Lose(err error) {
	if d.lost || d.closed {
		return
	}
	d.lost = true
	if appErr, ok := errors.FromError(err); ok {
		d.lostCause = appErr.Tag
	}
	if len(d.pending) > 0 && d.opts.Soon != nil {
		d.opts.Soon(d.Poll)
	}
}

// NewComputePipeline implements explicit.Device: WebGL 2 has no compute, so it fails with
// GPUFeatureUnavailable (metadata feature Compute).
func (d *GPUDevice) NewComputePipeline(explicit.ComputePipelineDesc) (explicit.ComputePipeline, error) {
	return nil, errors.New(tagGPUFeatureUnavailable, "the GL device has no compute pipelines", "feature", "Compute")
}

// NewComputeBindGroup implements explicit.Device: it fails with GPUFeatureUnavailable (metadata feature
// Compute), as NewComputePipeline does.
func (d *GPUDevice) NewComputeBindGroup(explicit.ComputePipeline, int, []explicit.Binding) (explicit.BindGroup, error) {
	return nil, errors.New(tagGPUFeatureUnavailable, "the GL device has no compute bind groups", "feature", "Compute")
}

// NewQuerySet implements explicit.Device: WebGL 2 has no timestamp queries, so it fails with
// GPUQueryUnsupported, as every device without them does.
func (d *GPUDevice) NewQuerySet(count int) (explicit.QuerySet, error) {
	return nil, errors.New(explicit.TagGPUQueryUnsupported, "the GL device has no timestamp queries", "count", count)
}

// NewSwapchain implements explicit.Device: the 2D renderer draws the canvas, so the device has no
// swapchain and fails with GLDeviceNoSwapchain.
func (d *GPUDevice) NewSwapchain(gpu.SurfaceHandle) (explicit.Swapchain, error) {
	return nil, errors.New(tagGLDeviceNoSwapchain, "the GL device draws into textures only; the 2D renderer draws the window")
}

// Close deletes every GL object that the device still has (none after Lose: they went with the context),
// and gives the reads that wait GLDeviceClosed and runs the OnComplete functions. It can be called twice.
// The context stays: it is the 2D renderer's.
//
// Flutter: no counterpart
func (d *GPUDevice) Close() error {
	if d.closed {
		return nil
	}
	if d.open != nil {
		_ = d.open.Submit() // what failed in it is no longer anyone's
	}
	for p := range d.pipelines {
		p.Destroy()
	}
	for b := range d.buffers {
		b.Destroy()
	}
	for t := range d.textures {
		t.Destroy()
	}
	for s := range d.samplers {
		s.Destroy()
	}
	if d.defaultSampler != 0 && !d.lost {
		d.gl.deleteSampler(d.defaultSampler)
	}
	d.defaultSampler = 0
	for key, fbo := range d.fbos {
		if !d.lost {
			d.gl.deleteFramebuffer(fbo)
		}
		delete(d.fbos, key)
	}
	for key := range d.programs {
		delete(d.programs, key) // a lost device's pipelines did not release theirs
	}
	d.closed = true
	d.Poll() // the reads and OnComplete of the last submissions
	return nil
}

// The extensions that the device asks for (their WebGL names; glLib also finds the GL_ names).
const (
	extColorBufferFloat   = "EXT_color_buffer_float"
	extTextureFloatLinear = "OES_texture_float_linear"
	extDrawBuffersIndexed = "OES_draw_buffers_indexed"
)

// The tags of the errors that the GPU device makes (rm4n0s/errors, R5).
const (
	// tagGLDeviceExtensionMissing: the context lacks an extension the device needs.
	tagGLDeviceExtensionMissing = "GLDeviceExtensionMissing"
	// tagGLDeviceNoSwapchain: NewSwapchain, which the device has not.
	tagGLDeviceNoSwapchain = "GLDeviceNoSwapchain"
	// tagGLDeviceReadFailed: a read whose fence failed, or of a buffer destroyed before it was read.
	tagGLDeviceReadFailed = "GLDeviceReadFailed"
	// tagGLDeviceClosed: a call on a device that is closed, or a device of a closed context.
	tagGLDeviceClosed = "GLDeviceClosed"
	// tagGLDeviceForeignResource: a resource of another device (a programmer error: a panic).
	tagGLDeviceForeignResource = "GLDeviceForeignResource"
	// tagGLDeviceWriteOutOfRange: a write outside a buffer (a programmer error: a panic).
	tagGLDeviceWriteOutOfRange = "GLDeviceWriteOutOfRange"
	// tagGLDeviceLevelInvalid: Level of a mip level the texture has not (a programmer error: a panic).
	tagGLDeviceLevelInvalid = "GLDeviceLevelInvalid"
	// tagGPUInvalidDescriptor: a description that the context cannot make (package gpu's tag).
	tagGPUInvalidDescriptor = "GPUInvalidDescriptor"
	// tagGPUFeatureUnavailable: a call that needs a feature WebGL 2 has not (package gpu's tag).
	tagGPUFeatureUnavailable = "GPUFeatureUnavailable"
)
