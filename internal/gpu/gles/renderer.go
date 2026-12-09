package gles

import (
	"image"
	"log/slog"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/ui"
)

// RendererOpts are the optional parameters of NewRenderer.
//
// Flutter: no counterpart
type RendererOpts struct {
	// Background is the color every frame is cleared to before the scene is drawn.
	// The default is opaque white.
	Background ui.Color
	// HasBackground says that Background was set, so that a transparent black
	// background can be asked for.
	HasBackground bool
	// RasterCacheAfter turns on the raster cache: a layer that a scene retains (it is
	// in this many consecutive scenes) is drawn into a texture that later frames draw
	// instead of its contents. Zero, the default, keeps nothing. The engine sets 3: the
	// layer of a RepaintBoundary that the framework did not repaint for three frames.
	RasterCacheAfter int
	// Damage makes Render tell the compositor which part of the window changed from
	// the frame before it, when the display has EGL_KHR_swap_buffers_with_damage (or
	// the EXT extension): the scene is compared with the last one of the window, and
	// the frame is still drawn whole. It costs a walk of the scene's layers for each
	// frame.
	Damage bool
	// Partial makes Render draw only the part of a window that changed (SPEC §9.1, "Damage", step 73.1):
	// each surface keeps its last frame in a texture of its own, a frame draws the box of what changed
	// from the frame before it into that texture, and the texture is copied to the window. It costs a
	// walk of the scene's layers for each frame, the copy, and a texture of the size of each window.
	Partial bool
	// NoKeptCommands flattens every picture of every frame, where a picture of the last frame drawn again under a translation by
	// whole pixels may otherwise have its commands moved (gpu.KeptCommands, step 73.2). The tests compare the two.
	NoKeptCommands bool
	// KeepOrder draws every item in its place in the order of the scene, where an item may otherwise join an earlier draw call that it
	// passes no overlapping draw for (step 77.2). The tests compare the two.
	KeepOrder bool
	// NoScroll draws the part of a frame that changed, where a frame of Partial whose only change is that the pictures in one clip
	// moved by whole pixels may otherwise move the pixels of the last frame and draw what came into view (gpu.FindScroll, step
	// 73.2). The tests compare the two.
	NoScroll bool
	// SkipUnsupported makes Render leave out what the renderer cannot draw yet,
	// and count it in LastFrame, instead of failing with GLNotImplemented. The
	// development examples use it to show what works.
	SkipUnsupported bool
	// OnContextRestored is called when the browser gives a lost WebGL context back (the web
	// only; an EGL context is never lost), from a goroutine of the browser's event: it must
	// hand over to the UI thread and ask for a frame, which draws whole after the renderer made
	// its resources again.
	OnContextRestored func()
	// ProgramCache keeps the binaries of the shader programs between runs (SPEC §9.7); none compiles every
	// program of every run. The web has no program binaries and ignores it.
	ProgramCache ProgramCache
	// RejectSoftware makes the first Attach fail with SoftwareRenderer, after it closes the context,
	// when GL_RENDERER names a rasterizer on the CPU (Software): the engine's auto then goes on to the
	// software renderer, which redraws only what changed (SPEC §9.6, step 32.3). A renderer that was
	// asked for by name does not set it.
	RejectSoftware bool
	// GPUDevice makes the renderer open a GPUDevice over its context at its first frame, for package gpu
	// (SPEC §27.13): the web's webgl renderer sets it. A context without EXT_color_buffer_float gets none.
	GPUDevice bool
	// OnDevice is told when the renderer opens its GPUDevice, loses it with the context and closes it, on
	// the UI thread, as explicit.RendererOpts.OnDevice is.
	OnDevice func(explicit.DeviceEvent)
	// Textures are the textures that texture layers show (SPEC §27.4); a texture layer draws one of the
	// renderer's GPUDevice, or the newest frame of a source of frames (package video, step 84.1), which needs no
	// GPUDevice. Nil when the app has none.
	Textures *explicit.TextureRegistry
	// Soon runs fn on the UI thread a little later; it is given to the GPUDevice (GPUDeviceOpts.Soon).
	Soon func(fn func())
	// Log is where the renderer says what it found out about its GPUDevice and its texture layers;
	// slog.Default() when nil.
	Log *slog.Logger
}

// Renderer is the GPU renderer: a gpu.Renderer that draws with OpenGL ES 3.0.
// This is its skeleton (step 3.1): Render clears the surface to the background
// color and presents it; the drawing of scenes arrives in steps 3.2 to 3.5.
//
// Flutter: no counterpart (flutter::Rasterizer)
type Renderer struct {
	open       func(gpu.SurfaceHandle) (*Context, *Surface, error)
	ctx        *Context
	surfaces   map[*glSurface]struct{}
	background [4]float32 // premultiplied
	bg         ui.Color   // the background as it was given
	skip       bool
	last       FrameStats
	res        *resources // the caches of paths, clip masks and images; made at the first frame
	cache      *layerCache
	// builder is the frame builder, kept between frames for the memory it holds.
	builder    frameBuilder
	programs   ProgramCache  // RendererOpts.ProgramCache
	opened     time.Duration // how long opening the context took
	cacheAfter int           // RendererOpts.RasterCacheAfter
	damage     bool          // RendererOpts.Damage
	partial    bool          // RendererOpts.Partial
	noKept     bool          // RendererOpts.NoKeptCommands
	keepOrder  bool          // RendererOpts.KeepOrder
	noScroll   bool          // RendererOpts.NoScroll
	reject     bool          // RendererOpts.RejectSoftware
	closed     bool
	// The GPUDevice of package gpu (RendererOpts.GPUDevice): wantDevice is the option, gpuDev the device
	// while it is open, and noDevice says that the context has none (no float color targets).
	wantDevice bool
	noDevice   bool
	gpuDev     *GPUDevice
	onDevice   func(explicit.DeviceEvent)
	textures   *explicit.TextureRegistry
	soon       func(fn func())
	log        *slog.Logger
	// beforePresent, when set, runs after a frame is drawn and before it is
	// presented, while its pixels can still be read back (tests).
	beforePresent func(w, h int) error
}

var _ gpu.Renderer = (*Renderer)(nil)

// glSurface is the gpu.Surface of a Renderer: an EGL surface.
type glSurface struct {
	r       *Renderer
	surface *Surface
	// tracker finds what a frame changes from the one before it, for
	// RendererOpts.Damage and RendererOpts.Partial.
	tracker *gpu.DamageTracker
	// frame keeps the last frame of the window, for RendererOpts.Partial: a framebuffer of the size
	// of the surface, which a frame draws into and which is then copied to the window. Nil until the
	// first frame, and after a lost context.
	frame *Framebuffer
	// kept are the commands of the pictures of the last frame (gpu.KeptCommands, step 73.2).
	kept *gpu.KeptCommands
	// scene is the scene of the last frame, and pixelsKept says that frame holds its pixels, so that a frame that only scrolled
	// moves them (gpu.FindScroll); scratch is the framebuffer they are moved through (OpenGL ES does not copy between overlapping
	// parts of one framebuffer), as large as the largest part moved, and sinceScroll the frames since the last that scrolled:
	// after shrinkWindow of them the scratch framebuffer is deleted.
	scene       *ui.Scene
	pixelsKept  bool
	scratch     *Framebuffer
	sinceScroll int
}

// invalidate makes the next frame of the surface draw whole and not move the pixels of the last one.
func (s *glSurface) invalidate() {
	s.tracker.Invalidate()
	s.scene, s.pixelsKept = nil, false
}

// Destroy releases the EGL surface and the texture of its last frame; doing it twice is safe.
//
// Flutter: no counterpart
func (s *glSurface) Destroy() {
	delete(s.r.surfaces, s)
	s.dropFrame()
	s.dropScratch()
	s.surface.Destroy()
}

// dropFrame gives the texture of the last frame back to the device's pool, which deletes it when
// it is not used again.
func (s *glSurface) dropFrame() {
	if s.frame != nil && s.r.ctx != nil && s.r.ctx.dev != nil {
		s.r.ctx.dev.ReleaseFramebuffer(s.frame)
	}
	s.frame = nil
	s.scene, s.pixelsKept = nil, false
}

// dropScratch deletes the framebuffer that the scrolls of the surface move pixels through.
func (s *glSurface) dropScratch() {
	if s.scratch != nil && s.r.ctx != nil && s.r.ctx.dev != nil {
		s.r.ctx.dev.deleteFramebuffer(s.scratch)
	}
	s.scratch = nil
}

func newRenderer(open func(gpu.SurfaceHandle) (*Context, *Surface, error), opts ...RendererOpts) *Renderer {
	if len(opts) > 1 {
		panic(errors.New(tagMultipleOptions, "pass at most one options value", "type", "RendererOpts", "count", len(opts)))
	}
	bg := ui.NewColor(0xFFFFFFFF)
	if len(opts) == 1 && opts[0].HasBackground {
		bg = opts[0].Background
	}
	a := float32(bg.A)
	var cache *layerCache
	after := 0
	if len(opts) == 1 && opts[0].RasterCacheAfter > 0 {
		after = opts[0].RasterCacheAfter
		cache = newLayerCache(after)
	}
	var o RendererOpts
	if len(opts) == 1 {
		o = opts[0]
	}
	log := o.Log
	if log == nil {
		log = slog.Default()
	}
	return &Renderer{
		wantDevice: o.GPUDevice, onDevice: o.OnDevice, textures: o.Textures, soon: o.Soon, log: log,
		cache:      cache,
		cacheAfter: after,
		damage:     len(opts) == 1 && opts[0].Damage,
		partial:    o.Partial,
		noKept:     o.NoKeptCommands,
		keepOrder:  o.KeepOrder,
		noScroll:   o.NoScroll,
		bg:         bg,
		reject:     len(opts) == 1 && opts[0].RejectSoftware,
		open:       open,
		surfaces:   map[*glSurface]struct{}{},
		skip:       len(opts) == 1 && opts[0].SkipUnsupported,
		programs:   programCacheOf(opts),
		background: [4]float32{float32(bg.R) * a, float32(bg.G) * a, float32(bg.B) * a, a},
	}
}

// programCacheOf is the program cache of the options, if there are options.
func programCacheOf(opts []RendererOpts) ProgramCache {
	if len(opts) == 1 {
		return opts[0].ProgramCache
	}
	return nil
}

// StartupReport says how the start went: how long the context took to open and how the shader programs made so
// far were made.
//
// Flutter: no counterpart
func (r *Renderer) StartupReport() gpu.StartupReport {
	rep := gpu.StartupReport{Context: r.opened}
	if r.ctx != nil && r.ctx.dev != nil {
		st := r.ctx.dev.ProgramStats()
		rep.Shaders = st.CompileTime + st.LoadTime
		rep.Built, rep.Cached, rep.Refused = st.Compiled, st.Loaded, st.Refused
	}
	return rep
}

var _ gpu.StartupReporter = (*Renderer)(nil)

// DeviceName returns GL_RENDERER, the name of the GPU (or of the software
// rasterizer) that draws, or "" before the first Attach has opened the context.
//
// Flutter: no counterpart
func (r *Renderer) DeviceName() string {
	if r.ctx == nil || r.ctx.dev == nil {
		return ""
	}
	return r.ctx.dev.Caps().Renderer
}

// Context returns the GL context of the renderer, which NewGPUDevice makes a device over; nil before
// the first Attach has opened it.
//
// Flutter: no counterpart
func (r *Renderer) Context() *Context { return r.ctx }

// Attach starts drawing into the native window of h. The first call opens the
// GL context (see Open for its failures) and so creates the device; later calls
// add a surface to the same context. It fails with RendererClosed after Close, and with
// SoftwareRenderer, with the context closed, when RendererOpts.RejectSoftware is set and GL_RENDERER names
// a rasterizer on the CPU.
//
// Flutter: no counterpart
func (r *Renderer) Attach(h gpu.SurfaceHandle) (gpu.Surface, error) {
	if r.closed {
		return nil, errors.New(tagRendererClosed, "the renderer was closed")
	}
	var s *Surface
	if r.ctx == nil {
		start := time.Now()
		ctx, first, err := r.open(h)
		if err != nil {
			return nil, err
		}
		r.opened = time.Since(start)
		if name := ctx.Device().Caps().Renderer; r.reject && Software(name) {
			first.Destroy()
			ctx.Close()
			return nil, errors.New(tagSoftwareRenderer, "the GL renderer is a rasterizer on the CPU", "renderer", name)
		}
		r.ctx, s = ctx, first
		if r.programs != nil {
			ctx.Device().SetProgramCache(r.programs)
		}
	} else {
		var err error
		if s, err = r.ctx.NewSurface(h); err != nil {
			return nil, err
		}
	}
	gs := &glSurface{r: r, surface: s, tracker: gpu.NewDamageTracker(), kept: gpu.NewKeptCommands()}
	gs.tracker.TextureVersion = r.textureVersion
	r.surfaces[gs] = struct{}{}
	return gs, nil
}

// Render makes the surface current, clears it to the background color, draws the
// scene over it and presents it. A nil scene is an empty one. It fails with
// RendererSurfaceInvalid when s is not a surface of this renderer or was
// destroyed, RendererSizeInvalid when the size is not positive, GLNotImplemented
// when the scene has something the renderer cannot draw yet (unless
// SkipUnsupported is set), and the errors of MakeCurrent and SwapBuffers. Nothing
// is presented when it fails.
//
// Flutter: no counterpart
func (r *Renderer) Render(s gpu.Surface, scene *ui.Scene, size ui.Size, dpr float32) error {
	_, err := r.render(s, scene, size, false)
	return err
}

// RenderCapture is Render that also returns the frame it drew, top row first, read
// back before it was presented (the content of a window is undefined after the
// swap). It also fails with GLReadPixelsFailed.
//
// Flutter: no counterpart
func (r *Renderer) RenderCapture(s gpu.Surface, scene *ui.Scene, size ui.Size, dpr float32) (*image.RGBA, error) {
	return r.render(s, scene, size, true)
}

func (r *Renderer) render(s gpu.Surface, scene *ui.Scene, size ui.Size, capture bool) (*image.RGBA, error) {
	gs, ok := s.(*glSurface)
	if r.closed || !ok || gs.r != r || gs.surface.destroyed {
		return nil, errors.New(tagRendererSurfaceInvalid, "the surface does not belong to this renderer or was destroyed")
	}
	w, h := int(size.Width), int(size.Height)
	if w <= 0 || h <= 0 {
		return nil, errors.New(tagRendererSizeInvalid, "the size to render must be positive", "width", size.Width, "height", size.Height)
	}
	if r.ctx.Lost() {
		// The browser took the context: there is nothing to draw with and nothing to show.
		// The frame after its restoration is drawn whole, and the GPU device went with it.
		r.loseDevice()
		gs.invalidate()
		if capture {
			return nil, errors.New(tagWebGLContextLost, "the WebGL context is lost; the next frame is drawn when the browser restores it")
		}
		return nil, nil
	}
	if err := r.recover(); err != nil {
		return nil, err
	}
	if err := r.ctx.MakeCurrent(gs.surface); err != nil {
		return nil, err
	}
	if err := r.openDevice(); err != nil {
		return nil, err
	}
	if r.gpuDev != nil {
		// The reads and OnComplete functions whose fences are signaled; what they do to GL is done
		// before the frame sets its state.
		r.gpuDev.Poll()
		// What the GPU device's submissions owe the 2D state (step 73.5).
		r.gpuDev.settle()
	}
	r.ctx.ResizeSurface(gs.surface, w, h)
	d := r.ctx.dev
	whole := image.Rect(0, 0, w, h)
	useDamage := r.damage && r.ctx.CanSwapWithDamage()
	if r.partial && (gs.frame == nil || gs.frame.Width() != w || gs.frame.Height() != h) {
		gs.dropFrame()
		fb, err := d.AcquireFramebuffer(w, h, false)
		if err != nil {
			gs.invalidate()
			return nil, err
		}
		gs.frame = fb
		// What the new texture holds is nothing of the frame before.
		gs.invalidate()
	}
	var dmg gpu.Damage
	if useDamage || r.partial {
		dmg = gs.tracker.Update(scene, w, h)
	}
	part := whole
	sd := sceneDraw{useCache: true}
	if r.partial && scene != nil {
		part = r.part(dmg, w, h)
		if r.damageScroll(gs, scene, w, h, &part, &sd) {
			dmg.Rects = sd.damage
		}
		d.BindFramebuffer(gs.frame)
	} else {
		d.BindFramebuffer(nil)
	}
	if r.partial {
		gs.scene, gs.pixelsKept = scene, false
	}
	if !r.noKept {
		sd.kept = gs.kept
	}
	d.SetScissor(false, 0, 0, 0, 0)
	d.ColorMask(true, true, true, true)
	d.Viewport(0, 0, w, h)
	if part == whole && sd.move == nil {
		// A frame that moves the kept pixels fills its boxes with the background instead (their box may be the whole surface: the
		// strip that came into view at the bottom and the row that left at the top).
		r.ctx.Clear(r.background[0], r.background[1], r.background[2], r.background[3])
	}
	sd.part = part
	scrolled, err := r.drawSceneWith(scene, w, h, sd)
	if err != nil {
		gs.invalidate()
		return nil, err
	}
	if sd.move != nil && !scrolled {
		// A layer in a frame of boxes: the frame was drawn whole instead.
		part, dmg = whole, gpu.Damage{Full: true}
	}
	if r.partial {
		gs.sinceScroll++
		if scrolled {
			gs.sinceScroll = 0
		} else if gs.sinceScroll >= shrinkWindow && gs.scratch != nil {
			gs.dropScratch()
		}
		if r.last.AtlasFull > 0 {
			// What was left out is drawn in the next frame, whatever changes in it.
			gs.invalidate()
		} else {
			gs.pixelsKept = true
		}
		d.BlitToWindow(gs.frame, w, h)
		r.last.DamagedPixels, r.last.DamageRects = w*h, 0
		if part != whole || scrolled {
			rects := dmg.Rects
			if len(rects) == 0 {
				rects = []image.Rectangle{part} // nothing changed: a pixel was drawn
			}
			r.last.DamagedPixels, r.last.DamageRects = 0, len(rects)
			for _, rc := range rects {
				r.last.DamagedPixels += rc.Dx() * rc.Dy()
			}
		}
	}
	if r.beforePresent != nil {
		if err := r.beforePresent(w, h); err != nil {
			return nil, err
		}
	}
	var img *image.RGBA
	if capture {
		var err error
		if img, err = r.ctx.ReadPixels(w, h); err != nil {
			return nil, err
		}
	}
	d.EndFrame()
	if !useDamage {
		return img, r.swapOrForget(gs, r.ctx.SwapBuffers(gs.surface))
	}
	r.last.DamagedPixels, r.last.DamageRects = w*h, 0
	if dmg.Full {
		return img, r.swapOrForget(gs, r.ctx.SwapBuffers(gs.surface))
	}
	rects := dmg.Rects
	if len(rects) == 0 {
		// Nothing changed: a pixel is the smallest damage there is.
		rects = []image.Rectangle{image.Rect(0, 0, 1, 1)}
	}
	r.last.DamagedPixels, r.last.DamageRects = 0, len(rects)
	for _, rc := range rects {
		r.last.DamagedPixels += rc.Dx() * rc.Dy()
	}
	return img, r.swapOrForget(gs, r.ctx.SwapBuffersWithDamage(gs.surface, h, rects))
}

// recover makes the renderer's resources again after the browser restored a lost context
// (see Context.rebuild): the caches of paths, clip masks and images, and the raster cache, were
// made with objects that are gone, so they are dropped without being released, and every
// surface reports its next frame as changed whole. The GPU device was lost with the context: the
// next frame opens another. It does nothing when no context was lost.
func (r *Renderer) recover() error {
	if lossy, ok := r.ctx.egl.(lossy); ok && lossy.needsRebuild() {
		// A context lost and restored between two frames: the device is told before anything is made again.
		r.loseDevice()
	}
	rebuilt, err := r.ctx.rebuild()
	if err != nil || !rebuilt {
		return err
	}
	r.res = nil
	if r.cacheAfter > 0 {
		r.cache = newLayerCache(r.cacheAfter)
	}
	for s := range r.surfaces {
		// The texture of the last frame and the scratch framebuffer went with the context: they are forgotten, not released.
		s.frame, s.scratch = nil, nil
		s.invalidate()
	}
	return nil
}

// part is the part of the surface to draw again for the damage: the box of what changed, or the
// whole surface when the damage is full, when the box is most of the surface, or when the
// background is neither opaque nor fully transparent (a fill could then differ from a clear by a
// level). A frame that changed nothing draws one pixel, as the explicit renderer does.
func (r *Renderer) part(dmg gpu.Damage, w, h int) image.Rectangle {
	whole := image.Rect(0, 0, w, h)
	if dmg.Full || (r.bg.A != 0 && r.bg.A != 1) {
		return whole
	}
	if len(dmg.Rects) == 0 {
		return image.Rect(0, 0, 1, 1)
	}
	part := dmg.Rects[0]
	for _, rc := range dmg.Rects[1:] {
		part = part.Union(rc)
	}
	if 4*part.Dx()*part.Dy() > 3*w*h {
		return whole
	}
	return part.Intersect(whole)
}

// damageScroll says whether the frame of the scene only scrolled from the last frame of the surface, whose pixels it keeps
// (gpu.FindScroll), and the boxes it draws then cover fewer pixels than part: it then sets part to their box and sd to draw them
// after moving the kept pixels. The rules of the explicit renderer apply: a background that is neither opaque nor fully transparent
// keeps no pixels, and boxes that cover most of the surface draw it whole.
func (r *Renderer) damageScroll(gs *glSurface, scene *ui.Scene, w, h int, part *image.Rectangle, sd *sceneDraw) bool {
	if r.noScroll || !gs.pixelsKept || (r.bg.A != 0 && r.bg.A != 1) {
		return false
	}
	s, ok := gpu.FindScroll(gs.scene, scene, w, h)
	if !ok {
		return false
	}
	boxes, area, ok := s.Boxes(w, h)
	if !ok || area >= part.Dx()*part.Dy() {
		return false
	}
	p := boxes[0]
	damage := []image.Rectangle{s.Clip}
	for _, rc := range boxes {
		p = p.Union(rc)
		if !rc.In(s.Clip) {
			damage = append(damage, rc)
		}
	}
	*part = p
	sd.boxes, sd.damage = boxes, damage
	// A frame of boxes draws each draw once for each box, which a group of the raster cache cannot be: it draws the layer's contents.
	sd.useCache = len(boxes) < 2
	sd.move = func() error { return r.moveKept(gs, s, w, h) }
	return true
}

// moveKept moves the pixels of the last frame inside the clip of a scroll, through the scratch framebuffer of the surface (OpenGL
// ES copies between two framebuffers, not between overlapping parts of one).
func (r *Renderer) moveKept(gs *glSurface, s gpu.Scroll, w, h int) error {
	delta := image.Pt(s.DX, s.DY)
	dst := s.Clip.Intersect(s.Clip.Add(delta)).Intersect(image.Rect(0, 0, w, h))
	if dst.Empty() {
		return nil
	}
	d := r.ctx.dev
	if gs.scratch == nil || gs.scratch.Width() < dst.Dx() || gs.scratch.Height() < dst.Dy() {
		sw, sh := dst.Dx(), dst.Dy()
		if gs.scratch != nil {
			sw, sh = max(sw, gs.scratch.Width()), max(sh, gs.scratch.Height())
			gs.dropScratch()
		}
		f, err := d.AcquireFramebuffer(sw, sh, false)
		if err != nil {
			return err
		}
		gs.scratch = f
	}
	d.MovePixels(gs.frame, gs.scratch, dst.Sub(delta), dst.Min)
	return nil
}

// swapOrForget returns the error of a swap, after forgetting the surface's last frame
// if it failed: what the compositor shows is then not that frame.
func (r *Renderer) swapOrForget(gs *glSurface, err error) error {
	if err != nil {
		gs.invalidate()
	}
	return err
}

// Invalidate says that the window of the surface lost its content (it was exposed),
// so that its next frame reports the whole window as changed.
//
// Flutter: no counterpart
func (r *Renderer) Invalidate(s gpu.Surface) {
	if gs, ok := s.(*glSurface); ok && gs.r == r {
		gs.invalidate()
	}
}

// LastFrame says what the last call of Render drew and left out.
//
// Flutter: no counterpart
func (r *Renderer) LastFrame() FrameStats { return r.last }

// Snapshot draws the scene into a new image of the size, without a window: the work
// of Picture.ToImage and Scene.ToImage. The scene is drawn over transparent pixels
// into a pooled framebuffer, which is read back; the pixels are premultiplied, top
// row first. The context must exist, so a surface has to have been attached at
// some point; it is made current with one of the live surfaces, or without any.
// It fails with RendererClosed, RendererNotAttached, RendererSizeInvalid,
// GLNotImplemented as Render does, and the errors of MakeCurrent, of the
// framebuffer's pool and of reading the pixels back.
//
// Flutter: no counterpart
func (r *Renderer) Snapshot(scene *ui.Scene, size ui.Size) (*image.RGBA, error) {
	if r.closed {
		return nil, errors.New(tagRendererClosed, "the renderer was closed")
	}
	if r.ctx == nil {
		return nil, errors.New(tagRendererNotAttached, "a snapshot needs the renderer's GL context, which the first Attach creates")
	}
	w, h := int(size.Width), int(size.Height)
	if w <= 0 || h <= 0 {
		return nil, errors.New(tagRendererSizeInvalid, "the size to render must be positive", "width", size.Width, "height", size.Height)
	}
	if r.ctx.Lost() {
		r.loseDevice()
		return nil, errors.New(tagWebGLContextLost, "the WebGL context is lost; the next frame is drawn when the browser restores it")
	}
	if err := r.recover(); err != nil {
		return nil, err
	}
	var err error
	for s := range r.surfaces {
		if err = r.ctx.MakeCurrent(s.surface); err == nil {
			break
		}
	}
	if len(r.surfaces) == 0 {
		err = r.ctx.MakeCurrentSurfaceless()
	}
	if err != nil {
		return nil, err
	}
	if r.gpuDev != nil {
		r.gpuDev.settle()
	}
	d := r.ctx.dev
	fb, err := d.AcquireFramebuffer(w, h, false)
	if err != nil {
		return nil, err
	}
	defer d.ReleaseFramebuffer(fb)
	defer d.BindFramebuffer(nil)
	d.BindFramebuffer(fb)
	d.SetScissor(false, 0, 0, 0, 0)
	d.ColorMask(true, true, true, true)
	d.Viewport(0, 0, w, h)
	r.ctx.Clear(0, 0, 0, 0)
	if err := r.drawScene(scene, w, h, false, image.Rect(0, 0, w, h)); err != nil {
		return nil, err
	}
	img, err := r.ctx.ReadPixels(w, h)
	if err != nil {
		return nil, err
	}
	d.EndFrame()
	return img, nil
}

var _ ui.Rasterizer = (*Renderer)(nil)

// RasterizeScene draws the scene into a new image of width x height pixels, as
// Snapshot does: the ui.Rasterizer of the GPU renderer, for Picture.ToImage and
// Scene.ToImage.
//
// Flutter: no counterpart
func (r *Renderer) RasterizeScene(scene *ui.Scene, width, height int) (*ui.Image, error) {
	img, err := r.Snapshot(scene, ui.Size{Width: float64(width), Height: float64(height)})
	if err != nil {
		return nil, err
	}
	return ui.NewImageFromRGBA(img.Pix, width, height), nil
}

// Close destroys every surface, the device and the context. Closing twice does
// nothing.
//
// Flutter: no counterpart
func (r *Renderer) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	if r.gpuDev != nil {
		r.gpuDev.settle()
	}
	r.releaseDevice(explicit.DeviceClosed, nil)
	for s := range r.surfaces {
		s.surface.Destroy()
	}
	r.surfaces = nil
	if r.ctx != nil {
		if r.cache != nil {
			r.cache.Release(r.ctx.dev.ReleaseFramebuffer)
		}
		if r.res != nil {
			// The context must be current to delete what the caches hold; the last
			// surface is destroyed already, so Close does it with the display only.
			r.res.release()
			r.res = nil
		}
		r.ctx.Close()
	}
	return nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagMultipleOptions        = "MultipleOptions"
	tagRendererClosed         = "RendererClosed"
	tagRendererNotAttached    = "RendererNotAttached"
	tagRendererSizeInvalid    = "RendererSizeInvalid"
	tagRendererSurfaceInvalid = "RendererSurfaceInvalid"
	tagSoftwareRenderer       = "SoftwareRenderer"
	tagWebGLContextLost       = "WebGLContextLost"
)
