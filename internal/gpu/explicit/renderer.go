package explicit

import (
	"encoding/binary"
	"image"
	"log/slog"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/ui"
)

// RendererOpts are the optional parameters of NewRenderer.
//
// Flutter: no counterpart
type RendererOpts struct {
	// Background is the color each frame is cleared to when HasBackground is set;
	// otherwise opaque white.
	Background ui.Color
	// HasBackground says that Background is set.
	HasBackground bool
	// KeepOrder draws every item in its place in the order of the scene, where an item may otherwise join an earlier draw call that it
	// passes no overlapping draw for. The tests compare the two.
	KeepOrder bool
	// NoKeptCommands flattens every picture of every frame, where a picture of the last frame drawn again under a translation by
	// whole pixels may otherwise have its commands moved (gpu.KeptCommands). The tests compare the two.
	NoKeptCommands bool
	// NoScroll draws the part of a frame that changed, where a frame whose only change is that the pictures in one clip moved by whole
	// pixels may otherwise move the pixels of the last frame and draw what came into view (gpu.FindScroll). The tests compare the two.
	NoScroll bool
	// Damage tells the compositor which part of a window changed in each frame, when
	// the device can (SPEC §9.1 "Damage", §9.4).
	Damage bool
	// RasterCacheAfter turns on the raster cache: a layer that a scene retains (it is in this
	// many consecutive scenes) is drawn into a texture that later frames draw instead of its
	// contents (SPEC §9.1 "Raster cache"). Zero, the default, keeps nothing. The engine sets 3:
	// the layer of a RepaintBoundary that the framework did not repaint for three frames.
	RasterCacheAfter int
	// Now is the clock of the device-loss rule (a second loss within 10 seconds of the first
	// ends the app); time.Now when nil. Tests set it.
	Now func() time.Time
	// Log is where a lost device is reported, at Info level, and a coverage atlas that is
	// full, once, at Warn level; nothing is logged when nil.
	Log *slog.Logger
	// OnCapture receives a capture whose read-back finishes after Draw returned, on a device
	// whose reads are asynchronous (WebGPU, SPEC §9.5): Draw then returns a nil image and a nil
	// error for the frame that asked, and OnCapture is called later, on the thread that
	// calls Draw, with the image or the error of the read. A device that finishes reads inside
	// Submit (Vulkan) returns the image from Draw as before. Without OnCapture a capture that is
	// late fails with RendererCaptureFailed.
	OnCapture func(img *image.RGBA, err error)
	// SkipUnsupported makes Draw leave out what the renderer cannot draw yet, and count
	// it in LastFrame, instead of failing with GPUNotImplemented. The development
	// examples use it to show what works.
	SkipUnsupported bool
	// OnDevice is told when the renderer opens its device, loses it and closes it (DeviceEvent), on the
	// thread that calls Draw and Close. The engine gives it to package gpu (SPEC §27.2).
	OnDevice func(DeviceEvent)
	// Textures is the registry of the textures that TextureLayers show (SPEC §27.4); nil when the app has none,
	// and a texture layer then draws nothing.
	Textures *TextureRegistry
}

// Renderer is the renderer for the explicit APIs (SPEC §9.3): the engine's renderer on
// Vulkan and WebGPU. Each window has a swapchain and an offscreen frame texture; a frame
// is drawn into the frame texture, then blitted into the swapchain image and presented.
// It draws everything the GLES renderer draws (SPEC §9.1): shapes, paths, clips, images, text,
// gradients, color filters, blend modes, layers, blurs, shadows and image filters, with the raster
// cache and damage tracking, and snapshots without a window (step 20.6).
//
// The device is opened at the first frame, with the handle of the first window, because
// the choice of a Vulkan device depends on the window.
//
// Flutter: no counterpart (flutter::Rasterizer)
type Renderer struct {
	open    func(gpu.SurfaceHandle) (Device, error)
	opts    RendererOpts
	dev     Device
	sampler Sampler
	// rotations is the uniform buffer of the blit: the pre-rotation of the swapchain, one entry
	// for each of the four rotations, a dynamic offset apart (blit.wgsl).
	rotations Buffer
	blit      map[TextureFormat]Pipeline
	windows   map[gpu.SurfaceHandle]*window
	closed    bool
	// cacheSaved is whether the pipeline cache was saved after the first frame.
	cacheSaved bool
	// atlasFullLogged is whether the log said that the coverage atlas was full.
	atlasFullLogged bool
	// pipes holds the pipelines of the primitives, one for each fixed blend.
	pipes map[pipeKey]Pipeline
	// mipSampler is the linear sampler of the downsampling pass, and imageSampler the one that
	// image draws use, which picks a mip level.
	mipSampler, imageSampler Sampler
	// res holds the textures that outlive a frame; made at the first frame.
	res *resources
	// layerPool are the free textures of layers, and dst the texture that holds a copy of the
	// pixels under a draw that blends in the shader.
	layerPool []*pooledTexture
	dst       Texture
	// filter is the pipeline of the image filter passes, made when first needed, and cache the
	// raster cache, nil when RendererOpts.RasterCacheAfter is 0.
	filter Pipeline
	cache  *gpu.LayerCache[Texture]
	// slots are the buffers of the frames in flight: the frame with number n uses slot
	// n % FramesInFlight, which the device has finished with when Begin returns.
	slots [FramesInFlight]frameSlot
	// builder is the frame builder, kept between frames for the memory it holds.
	builder frameBuilder
	frameNo int
	last    FrameStats
	// lost is whether the device was lost before, and lostAt when.
	lost   bool
	lostAt time.Time
}

// window is what the renderer keeps for one window.
type window struct {
	sc      Swapchain
	frame   Texture
	fw, fh  int
	tracker *gpu.DamageTracker
	// kept are the commands of the pictures of the last frame (step 72.5).
	kept *gpu.KeptCommands
	// scene is the scene of the last frame, and pixelsKept says that frame holds its pixels, so that
	// a frame that only scrolled moves them (gpu.FindScroll); scratch is the texture they are moved
	// through, as large as the largest part moved, and sinceScroll the frames since the last that
	// did: after shrinkWindow of them the texture is given back (step 72.6).
	scene       *ui.Scene
	pixelsKept  bool
	scratch     Texture
	sinceScroll int
}

// invalidate forgets the last frame: the next one is drawn and presented whole.
func (w *window) invalidate() {
	w.tracker.Invalidate()
	w.scene, w.pixelsKept = nil, false
}

// NewRenderer returns a renderer that has no device yet: open makes it at the first
// frame, from the handle of the first window.
//
// Flutter: no counterpart
func NewRenderer(open func(gpu.SurfaceHandle) (Device, error), opts ...RendererOpts) *Renderer {
	if len(opts) > 1 {
		panic(errors.New(tagMultipleOptions, "pass at most one options value", "type", "RendererOpts", "count", len(opts)))
	}
	r := &Renderer{open: open, blit: map[TextureFormat]Pipeline{}, pipes: map[pipeKey]Pipeline{}, windows: map[gpu.SurfaceHandle]*window{}}
	if len(opts) == 1 {
		r.opts = opts[0]
		if r.opts.RasterCacheAfter > 0 {
			r.cache = gpu.NewLayerCache[Texture](r.opts.RasterCacheAfter)
		}
	}
	return r
}

// background is the color a frame is cleared to.
func (r *Renderer) background() ui.Color {
	if r.opts.HasBackground {
		return r.opts.Background
	}
	return ui.NewColor(0xFFFFFFFF)
}

// Describe names the renderer and its device, as the device does, or "" before the first
// frame.
//
// Flutter: no counterpart
func (r *Renderer) Describe() string {
	if d, ok := r.dev.(interface{ Description() string }); ok {
		return d.Description()
	}
	return ""
}

// Draw draws one frame into the window of the handle, whose size is width x height
// pixels, and presents it; with capture it also reads the frame back, top row first.
// The first call opens the device and the swapchain (their errors are returned
// unchanged, such as VulkanLoadFailed or VulkanNoDevice). A swapchain that is out of date
// is configured again and the frame retried once.
//
// Flutter: no counterpart
func (r *Renderer) Draw(h gpu.SurfaceHandle, width, height int, scene *ui.Scene, capture bool) (*image.RGBA, error) {
	if r.closed {
		return nil, errors.New(tagRendererClosed, "the renderer was closed")
	}
	if width <= 0 || height <= 0 {
		return nil, errors.New(tagRendererSizeInvalid, "the size to render must be positive", "width", width, "height", height)
	}
	img, err := r.draw(h, width, height, scene, capture)
	if IsDevicePending(err) {
		return nil, nil // the backend is getting a device and says when it has one
	}
	if err == nil {
		r.savePipelineCache()
	}
	if err == nil || r.dev == nil || !isDeviceLost(err) {
		return img, err
	}
	// The device was lost (SPEC §9.4): every resource is made again, on a new device, and the frame
	// is drawn again. A second loss within lostWindow ends the app.
	now := r.now()
	if r.lost && now.Sub(r.lostAt) < lostWindow {
		return nil, err
	}
	r.lost, r.lostAt = true, now
	r.logInfo("the GPU device was lost, making it again", "err", err)
	r.releaseDevice(DeviceLost, err)
	img, err = r.draw(h, width, height, scene, capture)
	if IsDevicePending(err) {
		return nil, nil
	}
	return img, err
}

// savePipelineCache lets a device that keeps a pipeline cache save it after the first frame, so that a second start
// finds the pipelines that the first needed even if this process does not end cleanly.
func (r *Renderer) savePipelineCache() {
	if r.cacheSaved || r.dev == nil {
		return
	}
	r.cacheSaved = true
	if s, ok := r.dev.(interface{ SavePipelineCache() }); ok {
		s.SavePipelineCache()
	}
}

// StartupReport says how the start went, when the device can tell: how long it took to open and how its pipelines
// were made.
//
// Flutter: no counterpart
func (r *Renderer) StartupReport() gpu.StartupReport {
	if rep, ok := r.dev.(gpu.StartupReporter); ok {
		return rep.StartupReport()
	}
	return gpu.StartupReport{}
}

var _ gpu.StartupReporter = (*Renderer)(nil)

// PipelineLibrary says whether the device keeps a library of serialized pipelines (Direct3D 12's
// ID3D12PipelineLibrary, which vkd3d does not have, SPEC §9.8), when the device has the concept: its method
// HasPipelineLibrary. known is false for a device that does not.
//
// Flutter: no counterpart
func (r *Renderer) PipelineLibrary() (present, known bool) {
	if d, ok := r.dev.(interface{ HasPipelineLibrary() bool }); ok {
		return d.HasPipelineLibrary(), true
	}
	return false, false
}

var _ gpu.PipelineLibraryReporter = (*Renderer)(nil)

// lostWindow is how long a second loss of the device after a first one ends the app.
const lostWindow = 10 * time.Second

// isDeviceLost says whether the error is the loss of the device, from Vulkan or WebGPU.
func isDeviceLost(err error) bool {
	appErr, ok := errors.FromError(err)
	return ok && (appErr.Tag == TagVulkanDeviceLost || appErr.Tag == TagGPUDeviceLost)
}

// now is the clock of the device-loss rule.
func (r *Renderer) now() time.Time {
	if r.opts.Now != nil {
		return r.opts.Now()
	}
	return time.Now()
}

func (r *Renderer) draw(h gpu.SurfaceHandle, width, height int, scene *ui.Scene, capture bool) (*image.RGBA, error) {
	if r.dev == nil {
		dev, err := r.open(h)
		if err != nil {
			return nil, err
		}
		sampler, err := dev.NewSampler(SamplerDesc{MinFilter: FilterNearest, MagFilter: FilterNearest})
		if err != nil {
			_ = dev.Close()
			return nil, err
		}
		rotations, err := newRotationBuffer(dev)
		if err != nil {
			sampler.Destroy()
			_ = dev.Close()
			return nil, err
		}
		r.dev, r.sampler, r.rotations = dev, sampler, rotations
		if r.opts.OnDevice != nil {
			r.opts.OnDevice(DeviceEvent{Kind: DeviceOpened, Device: dev})
		}
	}
	w, err := r.window(h)
	if err != nil {
		return nil, err
	}
	if err := w.sc.Configure(width, height); err != nil {
		w.invalidate()
		return nil, err
	}
	if w.frame == nil || w.fw != width || w.fh != height {
		if w.frame != nil {
			w.frame.Destroy()
		}
		w.frame, err = r.dev.NewTexture(TextureDesc{Width: width, Height: height, Format: TextureFormatRGBA8Unorm, MipLevels: 1,
			Usage: TextureRenderTarget | TextureSampled | TextureCopySource})
		if err != nil {
			w.frame = nil
			return nil, err
		}
		w.fw, w.fh = width, height
		w.invalidate()
	}
	defer func() {
		if r.res != nil {
			r.res.endFrame()
			r.sweepLayers()
		}
	}()
	damage := r.damage(w, scene, width, height)
	part := r.part(damage, width, height)
	var scroll *gpu.Scroll
	var boxes []image.Rectangle
	if r.opts.Damage && !r.opts.NoScroll && w.pixelsKept {
		// A frame that scrolled damages all of what scrolled; moving the kept pixels leaves less to draw.
		if s, ok := gpu.FindScroll(w.scene, scene, width, height); ok {
			if b, area, ok := r.scrollBoxes(s, width, height); ok && area < part.Dx()*part.Dy() {
				scroll, boxes = &s, b
				part = boxes[0]
				damage = []image.Rectangle{s.Clip}
				for _, rc := range boxes {
					part = part.Union(rc)
					if !rc.In(s.Clip) {
						damage = append(damage, rc)
					}
				}
			}
		}
	}
	w.scene, w.pixelsKept = scene, false
	kept := w.kept
	if r.opts.NoKeptCommands {
		kept = nil
	}
	// A frame of boxes cuts each draw to the boxes, which a group of the raster cache cannot be: it draws the layers' contents.
	fb, err := r.build(scene, width, height, len(boxes) < 2, part, boxes, kept)
	if err == nil && fb.boxesFailed {
		// A layer in a frame of boxes: the frame is drawn whole instead.
		scroll, damage = nil, nil
		fb, err = r.build(scene, width, height, true, image.Rect(0, 0, width, height), nil, kept)
	}
	if err != nil {
		w.invalidate()
		return nil, err
	}
	if r.last.AtlasFull > 0 {
		// What was left out is drawn in the next frame, whatever changes in it.
		w.invalidate()
	}
	if scroll != nil {
		fb.stats.Scrolled = true
		r.last.Scrolled = true
	}
	img, err := r.frame(w, fb, width, height, damage, scroll, capture)
	if err != nil {
		w.invalidate()
		return nil, err
	}
	w.pixelsKept = r.last.AtlasFull == 0
	if r.cache != nil {
		r.cache.EndFrame(r.releaseLayer)
	}
	return img, nil
}

// window returns the state of the window, making its swapchain on first use.
func (r *Renderer) window(h gpu.SurfaceHandle) (*window, error) {
	if w, ok := r.windows[h]; ok {
		return w, nil
	}
	sc, err := r.dev.NewSwapchain(h)
	if err != nil {
		return nil, err
	}
	w := &window{sc: sc, tracker: gpu.NewDamageTracker(), kept: gpu.NewKeptCommands()}
	w.tracker.TextureVersion = r.textureVersion
	r.windows[h] = w
	return w, nil
}

// frame records, submits and presents one frame.
func (r *Renderer) frame(w *window, fb *frameBuilder, width, height int, damage []image.Rectangle, scroll *gpu.Scroll, capture bool) (*image.RGBA, error) {
	enc, err := r.dev.Begin()
	if err != nil {
		return nil, err
	}
	slot := &r.slots[r.frameNo%FramesInFlight]
	r.frameNo++
	img, err := w.sc.Acquire()
	if IsSwapchainOutOfDate(err) {
		if err = w.sc.Configure(width, height); err == nil {
			img, err = w.sc.Acquire()
		}
	}
	if err != nil {
		_ = enc.Submit() // an empty frame: the encoder must be closed
		return nil, err
	}
	blit, err := r.blitPipeline(img.Desc().Format)
	if err != nil {
		_ = enc.Submit()
		return nil, err
	}
	bg := r.background()

	// The pixels of the last frame that a scroll moved, then the background of the part, then the scene.
	w.sinceScroll++
	if scroll == nil && w.sinceScroll >= shrinkWindow && w.scratch != nil {
		w.scratch.Destroy() // the GPU finishes the frames that use it first
		w.scratch = nil
	}
	if scroll != nil {
		w.sinceScroll = 0
		if err := r.moveKept(enc, w, *scroll, width, height); err != nil {
			_ = enc.Submit()
			return nil, err
		}
	}
	if err := r.drawScene(enc, slot, w.frame, fb, width, height, bg); err != nil {
		_ = enc.Submit()
		return nil, err
	}

	// The blit into the swapchain image, whatever its format.
	group, err := r.blitGroup(blit, w.frame, r.sampler)
	if err != nil {
		_ = enc.Submit()
		return nil, err
	}
	// The blit covers the whole image, so the pass does not load it. The uniform tells the
	// shader the pre-rotation of the swapchain (blit.wgsl).
	rotation := w.sc.PreRotation()
	pass := enc.BeginPass(img, LoadDontCare, bg)
	pass.SetPipeline(blit)
	pass.SetBindGroup(0, group, r.rotationOffset(rotation))
	pass.Draw(3, 1, 0, 0)
	pass.End()

	var shot *image.RGBA
	var returned, sync bool
	if capture {
		enc.ReadTexture(w.frame, image.Rect(0, 0, width, height), func(i *image.RGBA, err error) {
			if !returned {
				shot, sync = i, true
				return
			}
			// The device finished the read after Draw returned.
			if r.opts.OnCapture != nil {
				r.opts.OnCapture(i, err)
			}
		})
	}
	r.last.DamagedPixels, r.last.DamageRects = width*height, 0
	if r.opts.Damage && damage != nil {
		r.last.DamagedPixels, r.last.DamageRects = 0, len(damage)
		for _, rc := range damage {
			r.last.DamagedPixels += rc.Dx() * rc.Dy()
		}
	}
	err = enc.Submit()
	returned = true
	if err != nil {
		return nil, err
	}
	late := capture && !sync && r.opts.OnCapture != nil
	if capture && shot == nil && !late {
		return nil, errors.New(tagRendererCaptureFailed, "the device did not deliver the frame it was asked to read back")
	}
	if err := w.sc.Present(RotateRects(damage, width, height, rotation)); err != nil {
		return nil, err
	}
	if w.sc.Stale() {
		if err := r.blitAgain(w, width, height, bg); err != nil {
			return nil, err
		}
	}
	return shot, nil
}

// blitAgain puts the frame texture into a new swapchain, once, after the surface turned: the
// frame just presented was rotated for the old pre-transform, and an app that draws nothing more
// would keep it (the system rotates it, correctly, but at a cost).
func (r *Renderer) blitAgain(w *window, width, height int, bg ui.Color) error {
	if err := w.sc.Configure(width, height); err != nil {
		return err
	}
	enc, err := r.dev.Begin()
	if err != nil {
		return err
	}
	img, err := w.sc.Acquire()
	if err != nil {
		_ = enc.Submit() // an empty frame: the encoder must be closed
		return err
	}
	blit, err := r.blitPipeline(img.Desc().Format)
	if err != nil {
		_ = enc.Submit()
		return err
	}
	group, err := r.blitGroup(blit, w.frame, r.sampler)
	if err != nil {
		_ = enc.Submit()
		return err
	}
	rotation := w.sc.PreRotation()
	pass := enc.BeginPass(img, LoadDontCare, bg)
	pass.SetPipeline(blit)
	pass.SetBindGroup(0, group, r.rotationOffset(rotation))
	pass.Draw(3, 1, 0, 0)
	pass.End()
	if err := enc.Submit(); err != nil {
		return err
	}
	return w.sc.Present(nil)
}

// damage returns the rectangles to tell the compositor about, from the top left; nil
// means the whole window. A frame that changed nothing is a pixel, the smallest damage.
func (r *Renderer) damage(w *window, scene *ui.Scene, width, height int) []image.Rectangle {
	if !r.opts.Damage {
		return nil
	}
	d := w.tracker.Update(scene, width, height)
	if d.Full {
		return nil
	}
	if len(d.Rects) == 0 {
		return []image.Rectangle{image.Rect(0, 0, 1, 1)}
	}
	return d.Rects
}

// maxScrollBoxes is the most boxes a frame that scrolled draws; more are joined into one.
const maxScrollBoxes = 8

// scrollBoxes are the boxes of the surface to draw in a frame that scrolled, what the moved pixels do not give joined where they
// overlap, and the pixels they cover; false when they are most of the surface or the background does not let the pixels be kept
// (as part has it).
func (r *Renderer) scrollBoxes(s gpu.Scroll, width, height int) ([]image.Rectangle, int, bool) {
	if bg := r.background(); bg.A != 0 && bg.A != 1 {
		return nil, 0, false
	}
	surface := image.Rect(0, 0, width, height)
	var boxes []image.Rectangle
	for _, rc := range s.Redraw {
		if rc = rc.Intersect(surface); !rc.Empty() {
			boxes = append(boxes, rc)
		}
	}
	// Make the boxes disjoint (a draw is cut to each box it reaches, and two that overlap would draw it twice there): two that
	// overlap are joined when their box is not much larger than they are, and otherwise the first is cut out of the second.
	for changed := true; changed && len(boxes) <= 4*maxScrollBoxes; {
		changed = false
		for i := 0; i < len(boxes) && !changed; i++ {
			for j := i + 1; j < len(boxes); j++ {
				a, b := boxes[i], boxes[j]
				if !a.Overlaps(b) {
					continue
				}
				changed = true
				if u := a.Union(b); 2*u.Dx()*u.Dy() <= 3*(a.Dx()*a.Dy()+b.Dx()*b.Dy()) {
					boxes[i] = u
					boxes = append(boxes[:j], boxes[j+1:]...)
				} else {
					boxes = append(append(boxes[:j:j], subtractRect(b, a)...), boxes[j+1:]...)
				}
				break
			}
		}
	}
	if len(boxes) == 0 {
		return nil, 0, false
	}
	if len(boxes) > maxScrollBoxes {
		all := boxes[0]
		for _, rc := range boxes[1:] {
			all = all.Union(rc)
		}
		boxes = []image.Rectangle{all}
	}
	area := 0
	for _, rc := range boxes {
		area += rc.Dx() * rc.Dy()
	}
	if 4*area > 3*width*height {
		return nil, 0, false
	}
	return boxes, area, true
}

// subtractRect returns the parts of b outside a, as up to four rectangles: the bands above and below a, and those beside it.
func subtractRect(b, a image.Rectangle) []image.Rectangle {
	i := a.Intersect(b)
	if i.Empty() {
		return []image.Rectangle{b}
	}
	var out []image.Rectangle
	if i.Min.Y > b.Min.Y {
		out = append(out, image.Rect(b.Min.X, b.Min.Y, b.Max.X, i.Min.Y))
	}
	if i.Max.Y < b.Max.Y {
		out = append(out, image.Rect(b.Min.X, i.Max.Y, b.Max.X, b.Max.Y))
	}
	if i.Min.X > b.Min.X {
		out = append(out, image.Rect(b.Min.X, i.Min.Y, i.Min.X, i.Max.Y))
	}
	if i.Max.X < b.Max.X {
		out = append(out, image.Rect(i.Max.X, i.Min.Y, b.Max.X, i.Max.Y))
	}
	return out
}

// moveKept moves the pixels of the last frame inside the clip of a scroll, through the scratch texture of the window (a copy cannot
// read and write overlapping parts of one texture).
func (r *Renderer) moveKept(enc Encoder, w *window, s gpu.Scroll, width, height int) error {
	delta := image.Pt(s.DX, s.DY)
	dst := s.Clip.Intersect(s.Clip.Add(delta)).Intersect(image.Rect(0, 0, width, height))
	if dst.Empty() {
		return nil
	}
	if w.scratch == nil || w.scratch.Desc().Width < dst.Dx() || w.scratch.Desc().Height < dst.Dy() {
		sw, sh := dst.Dx(), dst.Dy()
		if w.scratch != nil {
			sw, sh = max(sw, w.scratch.Desc().Width), max(sh, w.scratch.Desc().Height)
			w.scratch.Destroy()
		}
		t, err := r.dev.NewTexture(TextureDesc{Width: sw, Height: sh, Format: TextureFormatRGBA8Unorm, MipLevels: 1, Usage: TextureCopySource})
		if err != nil {
			w.scratch = nil
			return err
		}
		w.scratch = t
	}
	enc.CopyTexture(w.frame, dst.Sub(delta), w.scratch, image.Point{})
	enc.CopyTexture(w.scratch, image.Rect(0, 0, dst.Dx(), dst.Dy()), w.frame, dst.Min)
	return nil
}

// part is the part of the surface to draw again for the damage: the box of what changed, or the whole surface when that is most of
// it, or when the background is neither opaque nor fully transparent (a fill could then differ from a clear by a level).
func (r *Renderer) part(damage []image.Rectangle, width, height int) image.Rectangle {
	whole := image.Rect(0, 0, width, height)
	if bg := r.background(); damage == nil || (bg.A != 0 && bg.A != 1) {
		return whole
	}
	part := damage[0]
	for _, rc := range damage[1:] {
		part = part.Union(rc)
	}
	if 4*part.Dx()*part.Dy() > 3*width*height {
		return whole
	}
	return part.Intersect(whole)
}

// build flattens the scene and makes its instances, and the textures they need. It fails with
// GPUNotImplemented for a feature the renderer cannot draw, unless SkipUnsupported is set, and
// records what the frame is in LastFrame. Only the part of the surface is drawn. kept, when not nil, keeps the commands of the
// pictures between the frames of a window (gpu.KeptCommands).
func (r *Renderer) build(scene *ui.Scene, width, height int, useCache bool, part image.Rectangle, boxes []image.Rectangle, kept *gpu.KeptCommands) (*frameBuilder, error) {
	r.last = FrameStats{}
	if r.res == nil {
		res, err := newResources(r.dev)
		if err != nil {
			return nil, err
		}
		r.res = res
	}
	r.res.beginFrame()
	tiles0, clips0, images0, asks0 := r.res.masks.Rasterized, r.res.clipMasksBuilt, r.res.imagesUploaded, r.res.masks.Requests
	fb := &r.builder
	fb.reset(width, height, r.opts.SkipUnsupported, r.res)
	fb.keepOrder = r.opts.KeepOrder
	fb.textures, fb.dev, fb.log = r.opts.Textures, r.dev, r.opts.Log
	if len(boxes) > 1 {
		if err := fb.startBoxes(boxes, r.background()); err != nil {
			return nil, err
		}
	} else if part != fb.part {
		if err := fb.startPart(part, r.background()); err != nil {
			return nil, err
		}
	}
	if scene != nil {
		fo := gpu.FlattenOpts{Bounds: ui.NewRectFromLTWH(0, 0, float64(width), float64(height)), Part: rectOf(part), Kept: kept}
		if len(boxes) > 1 {
			fo.Boxes = make([]ui.Rect, len(boxes))
			for i, b := range boxes {
				fo.Boxes[i] = rectOf(b)
			}
		}
		if useCache && r.cache != nil {
			fb.cache = r.cache
			r.cache.BeginFrame(scene.Root())
			// A texture changes without the scene changing: a layer that shows one is never kept (SPEC §27.4).
			fo.Boundary = func(l ui.Layer) bool { return !l.HasTexture() && r.cache.Boundary(l) }
			fo.Retained = fb.retained
		}
		if err := gpu.FlattenFunc(scene, fb.command, fo); err != nil {
			return nil, err
		}
		if kept != nil {
			fb.stats.PicturesMoved = kept.Reused
		}
	}
	fb.stats.Instances = fb.items(pipeShape) + fb.items(pipeMask) + fb.items(pipeImage)
	fb.stats.Vertices, fb.stats.Batches = fb.items(pipeVertices), len(fb.calls)
	fb.stats.TilesRasterized = r.res.masks.Rasterized - tiles0
	fb.stats.AtlasRequests = r.res.masks.Requests - asks0
	fb.stats.ClipMasksBuilt = r.res.clipMasksBuilt - clips0
	fb.stats.ImagesUploaded = r.res.imagesUploaded - images0
	r.last = fb.stats
	if fb.stats.AtlasFull > 0 && !r.atlasFullLogged {
		// Once: the frames that follow are likely to be the same.
		r.atlasFullLogged = true
		if r.opts.Log != nil {
			r.opts.Log.Warn("the coverage atlas is full: the GPU renderer left out the shapes that did not fit (logged once)",
				"shapes", fb.stats.AtlasFull, "pages", r.res.masks.Atlas().Stats().Pages, "commands", fb.stats.Commands)
		}
	}
	return fb, nil
}

// LastFrame says what the last call of Draw drew and left out.
//
// Flutter: no counterpart
func (r *Renderer) LastFrame() FrameStats { return r.last }

// rotationUniformSize is the size of the Blit uniform of blit.wgsl: a vec4<u32> whose first
// component is the rotation.
const rotationUniformSize = 16

// newRotationBuffer makes the buffer that holds the Blit uniform of each rotation, one entry for
// each of the four, a UniformOffsetAlignment apart, so that a draw picks one with its dynamic
// offset. It is written once.
func newRotationBuffer(dev Device) (Buffer, error) {
	align := dev.Limits().UniformOffsetAlignment
	b, err := dev.NewBuffer(4*align, BufferUniform)
	if err != nil {
		return nil, err
	}
	data := make([]byte, 4*align)
	for rot := Rotation0; rot <= Rotation270; rot++ {
		binary.LittleEndian.PutUint32(data[int(rot)*align:], uint32(rot))
	}
	dev.WriteBuffer(b, 0, data)
	return b, nil
}

// rotationOffset is the dynamic offset of the Blit uniform of the rotation.
func (r *Renderer) rotationOffset(rot Rotation) uint32 {
	return uint32(int(rot) * r.dev.Limits().UniformOffsetAlignment)
}

// blitGroup makes group 0 of the blit pipeline: the texture to copy, its sampler and the Blit
// uniform. The draw gives the offset of the rotation to SetBindGroup (rotationOffset; 0 for none).
func (r *Renderer) blitGroup(pipe Pipeline, src Texture, s Sampler) (BindGroup, error) {
	return r.dev.NewBindGroup(pipe, 0, []Binding{
		{Binding: 0, Texture: src},
		{Binding: 1, Sampler: s},
		{Binding: 2, Buffer: r.rotations, Size: rotationUniformSize},
	})
}

// blitPipeline returns the pipeline that copies the frame texture into an image of the
// format, made once.
func (r *Renderer) blitPipeline(format TextureFormat) (Pipeline, error) {
	if p, ok := r.blit[format]; ok {
		return p, nil
	}
	p, err := r.dev.NewPipeline(PipelineDesc{Shader: ShaderBlit, VertexEntry: "vs_main", FragmentEntry: "fs_main", Target: format})
	if err != nil {
		return nil, err
	}
	r.blit[format] = p
	return p, nil
}

// Release destroys what the renderer keeps for the window of the handle, which must
// still exist; a handle that was never drawn into is ignored.
//
// Flutter: no counterpart
func (r *Renderer) Release(h gpu.SurfaceHandle) {
	w, ok := r.windows[h]
	if !ok {
		return
	}
	delete(r.windows, h)
	if w.frame != nil {
		w.frame.Destroy()
	}
	if w.scratch != nil {
		w.scratch.Destroy()
	}
	w.sc.Destroy()
}

// Invalidate says that the window lost its content, so that its next frame is presented
// whole; a handle that was never drawn into is ignored.
//
// Flutter: no counterpart
func (r *Renderer) Invalidate(h gpu.SurfaceHandle) {
	if w, ok := r.windows[h]; ok {
		w.invalidate()
	}
}

// Close destroys the windows' state and the device. It can be called twice.
//
// Flutter: no counterpart
func (r *Renderer) Close() {
	if r.closed {
		return
	}
	r.closed = true
	r.releaseDevice(DeviceClosed, nil)
}

// IdleWaiter is implemented by a Device that can wait for the GPU to finish the work that was committed (Metal's, which an iOS app
// needs before it enters the background).
//
// Flutter: no counterpart
type IdleWaiter interface {
	// WaitIdle returns when the GPU has nothing left to do for the app.
	WaitIdle()
}

// Suspend waits for the GPU to finish what was committed, when the device can say so (IdleWaiter), so that the app can go to the
// background with no GPU work left, and says whether it waited. The next frame goes on as before.
//
// Flutter: no counterpart
func (r *Renderer) Suspend() bool {
	if w, ok := r.dev.(IdleWaiter); ok {
		w.WaitIdle()
		return true
	}
	return false
}

// releaseDevice destroys everything that belongs to the device, the device included, and leaves
// the renderer as it was before the first frame: the next frame opens a device again. Errors of
// the destruction are the lost device's business and are ignored. kind and err are what OnDevice is
// told, before anything is destroyed.
func (r *Renderer) releaseDevice(kind DeviceEventKind, err error) {
	if r.dev != nil && r.opts.OnDevice != nil {
		r.opts.OnDevice(DeviceEvent{Kind: kind, Device: r.dev, Err: err})
	}
	if r.dev != nil && r.opts.Textures != nil {
		r.opts.Textures.DropDevice(r.dev)
	}
	r.cacheSaved = false
	for h := range r.windows {
		r.Release(h)
	}
	for f, p := range r.blit {
		p.Destroy()
		delete(r.blit, f)
	}
	r.destroyPools()
	if r.cache != nil {
		r.cache.Release(func(t Texture) { t.Destroy() })
		r.cache = gpu.NewLayerCache[Texture](r.opts.RasterCacheAfter)
	}
	if r.filter != nil {
		r.filter.Destroy()
		r.filter = nil
	}
	if r.res != nil {
		r.res.release()
		r.res = nil
	}
	for k, p := range r.pipes {
		p.Destroy()
		delete(r.pipes, k)
	}
	if r.mipSampler != nil {
		r.mipSampler.Destroy()
		r.mipSampler = nil
	}
	if r.imageSampler != nil {
		r.imageSampler.Destroy()
		r.imageSampler = nil
	}
	for i := range r.slots {
		r.slots[i].destroy()
	}
	if r.sampler != nil {
		r.sampler.Destroy()
		r.sampler = nil
	}
	if r.rotations != nil {
		r.rotations.Destroy()
		r.rotations = nil
	}
	if r.dev != nil {
		_ = r.dev.Close()
		r.dev = nil
	}
}

// logInfo logs at Info level when the renderer has a logger.
func (r *Renderer) logInfo(msg string, args ...any) {
	if r.opts.Log != nil {
		r.opts.Log.Info(msg, args...)
	}
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagMultipleOptions       = "MultipleOptions"
	tagRendererCaptureFailed = "RendererCaptureFailed"
	tagRendererClosed        = "RendererClosed"
	tagRendererSizeInvalid   = "RendererSizeInvalid"
)

// RotateRects turns rectangles of a width x height window, from its top left, into the rectangles
// of the image that is drawn with the pre-rotation: the image has the frame rotated clockwise by it
// (SPEC §24.4). nil stays nil (the whole window).
//
// Flutter: no counterpart
func RotateRects(rects []image.Rectangle, width, height int, rotation Rotation) []image.Rectangle {
	if rotation == Rotation0 || rects == nil {
		return rects
	}
	out := make([]image.Rectangle, len(rects))
	for i, r := range rects {
		switch rotation {
		case Rotation90:
			out[i] = image.Rect(height-r.Max.Y, r.Min.X, height-r.Min.Y, r.Max.X)
		case Rotation180:
			out[i] = image.Rect(width-r.Max.X, height-r.Max.Y, width-r.Min.X, height-r.Min.Y)
		case Rotation270:
			out[i] = image.Rect(r.Min.Y, width-r.Max.X, r.Max.Y, width-r.Min.X)
		default:
			out[i] = r
		}
	}
	return out
}

// textureVersion is the version of a registered texture, for the damage tracker.
func (r *Renderer) textureVersion(id int64) uint64 {
	if r.opts.Textures == nil {
		return 0
	}
	return r.opts.Textures.Version(id)
}
