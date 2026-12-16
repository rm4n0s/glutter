//go:build ios

// Command issueapp is the app of the Simulator tests of reported issues (internal/issues; steps 47.1 and 50.1). It runs the iOS
// platform with a handler of its own and, at the first frame, runs the reproduction that GLUTTER_ISSUE (issues.Env) names, prints
// the lines of its report and then issues.DoneLine, or issues.FailedLine with the error:
//
//   - atlas-full (step 47.1): the explicit renderer over the Metal device of the Simulator, opened as the engine opens it and strict
//     (nothing left out), draws the frames of issues.RunAtlasFull into a texture of their size (1920x1080, whatever the phone's
//     screen is) and reads each frame back.
//   - soft-mipmaps (step 50.1): shmwindow, the software renderer of the engine, draws the frames of issues.RunSoftMipmaps into the
//     IOSurfaces of the window, one frame each, with the numbers of its cache of mipmap chains.
//   - guard-allocs (step 53.1): issues.RunGuardAllocs measures framework allocations and checks panic context without drawing.
//   - still-hover (step 59.1): issues.RunStillHover moves the iPad pointer through the platform's path of a hover (ios.Platform.SendHover:
//     the conversion of what UIHoverGestureRecognizer reports and the platform's pointer converter) and reports the hovers that reached
//     the handler.
//   - metal-layer (step 64.1): a Metal swap chain on the window's layer, as the engine makes it, configured at the view's size;
//     then the app asks for the other orientation (landscape from portrait) and configures it again at the turned size, and reports what the layers
//     were after each (metal.SwapchainLayer).
package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/gpu"
	"github.com/rm4n0s/glutter/internal/gpu/explicit"
	"github.com/rm4n0s/glutter/internal/gpu/metal"
	"github.com/rm4n0s/glutter/internal/gpu/shmwindow"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/platform/ios"
	"github.com/rm4n0s/glutter/ui"
)

// handler is a platform.Handler that runs the issue at the first frame.
type handler struct {
	platform.NopHandler
	p        *ios.Platform
	w        platform.Window
	size     ui.Size
	ran      bool
	pointers []ui.PointerData // what OnPointer got since the last take
	layer    *metalLayer      // the metal-layer issue while the view turns
}

// metalLayer is the run of the metal-layer issue, which lasts until the view has turned.
type metalLayer struct {
	sc    explicit.Swapchain
	first ui.Size
	rep   issues.MetalLayerReport
}

func (h *handler) OnPointer(data []ui.PointerData) { h.pointers = append(h.pointers, data...) }

func (h *handler) OnMetrics(_ ui.ViewID, m platform.ViewMetrics) { h.size = m.PhysicalSize }

func (h *handler) OnFrame(_ ui.ViewID, _ time.Duration) {
	if h.layer != nil {
		h.turnedMetalLayer()
		return
	}
	if h.ran || h.size.Width == 0 {
		return
	}
	h.ran = true
	if os.Getenv(issues.Env) == issues.MetalLayerName {
		if err := h.startMetalLayer(); err != nil {
			fmt.Printf("%s %+v\n", issues.FailedLine, err)
		}
		return
	}
	lines, err := h.run(os.Getenv(issues.Env))
	for _, line := range lines {
		fmt.Println(line)
	}
	if err != nil {
		fmt.Printf("%s %+v\n", issues.FailedLine, err)
		return
	}
	fmt.Println(issues.DoneLine)
}

// run runs the issue and returns the lines of its report, those of the frames before an error too.
func (h *handler) run(issue string) ([]string, error) {
	switch issue {
	case issues.AtlasFullName:
		return runAtlasFull()
	case issues.SoftMipmapsName:
		return h.runSoftMipmaps()
	case issues.GuardAllocsName:
		return issues.RunGuardAllocs().Lines(), nil
	case issues.StillHoverName:
		return issues.RunStillHover(hoverPointer{h}, 1).Lines(), nil
	}
	return nil, errors.New(tagIssueAppIssueUnknown, "GLUTTER_ISSUE is not an issue that the app reproduces", "value", issue,
		"known", issues.AtlasFullName+" "+issues.SoftMipmapsName+" "+issues.GuardAllocsName+" "+issues.StillHoverName+" "+issues.MetalLayerName)
}

// startMetalLayer makes the swap chain of the metal-layer issue on the window's layer, as newMetalRenderer of the engine does,
// configures it at the view's size, adds its layers to the report and asks the scene to turn.
func (h *handler) startMetalLayer() error {
	d, err := metal.Open(metal.Options{})
	if err != nil {
		return err
	}
	sc, err := d.NewSwapchain(h.w.NativeSurface())
	if err != nil {
		return err
	}
	h.layer = &metalLayer{sc: sc, first: h.size, rep: issues.MetalLayerReport{Platform: "ios"}}
	if err := h.layer.configure(h.size); err != nil {
		return err
	}
	// The scene turns away from the orientation it started in: a launch can find the Simulator still in the landscape of the run
	// before, and asking for that again would change nothing.
	if h.size.Width > h.size.Height {
		h.p.RequestOrientations(ios.OrientationPortrait)
	} else {
		h.p.RequestOrientations(ios.OrientationLandscape)
	}
	return nil
}

// turnedMetalLayer configures the swap chain again once the view has another size, prints the report and ends the run.
func (h *handler) turnedMetalLayer() {
	if h.size == h.layer.first {
		return
	}
	l := h.layer
	h.layer = nil
	err := l.configure(h.size)
	for _, line := range l.rep.Lines() {
		fmt.Println(line)
	}
	if err != nil {
		fmt.Printf("%s %+v\n", issues.FailedLine, err)
		return
	}
	fmt.Println(issues.DoneLine)
}

// configure configures the swap chain at the size and adds what its layers are to the report.
func (l *metalLayer) configure(size ui.Size) error {
	if err := l.sc.Configure(int(size.Width), int(size.Height)); err != nil {
		return err
	}
	info, ok := metal.SwapchainLayer(l.sc)
	if !ok {
		return errors.New(tagIssueAppNotMetal, "the swap chain is not the Metal swap chain of NewSwapchain")
	}
	l.rep.States = append(l.rep.States, issues.MetalLayerState{DrawableW: info.Drawable.X, DrawableH: info.Drawable.Y,
		ViewW: info.View.X, ViewH: info.View.Y, LayerW: info.Layer.X, LayerH: info.Layer.Y, Mask: info.Mask})
	return nil
}

// hoverPointer is the iPad pointer of the still-hover issue: the platform's path of a hover, which calls the handler's OnPointer on the
// UI thread before SendHover returns. The places of the issue are physical pixels, as SendHover takes them.
type hoverPointer struct{ h *handler }

func (m hoverPointer) Enter(x, y float64)  { m.h.p.SendHover(x, y, true) }
func (m hoverPointer) Motion(x, y float64) { m.h.p.SendHover(x, y, false) }
func (m hoverPointer) Take() []ui.PointerData {
	out := m.h.pointers
	m.h.pointers = nil
	return out
}

// runAtlasFull draws the frames of the atlas issue with the explicit renderer on Metal, strict, as newMetalRenderer of the engine
// makes it, into an off-screen swap chain of the frame's size.
func runAtlasFull() ([]string, error) {
	r := explicit.NewRenderer(func(gpu.SurfaceHandle) (explicit.Device, error) {
		d, err := metal.Open(metal.Options{})
		if err != nil {
			return nil, err
		}
		return offscreenDevice{d}, nil
	}, explicit.RendererOpts{Background: ui.NewColor(0xFFFFFFFF), HasBackground: true})
	defer r.Close()
	rep, _, err := issues.RunAtlasFull(func(scene *ui.Scene, w, h int) (*image.RGBA, issues.AtlasFullStats, error) {
		img, err := r.Draw(gpu.SurfaceHandle{}, w, h, scene, true)
		if err != nil {
			return nil, issues.AtlasFullStats{}, err
		}
		st := r.LastFrame()
		return img, issues.AtlasFullStats{TilesRasterized: st.TilesRasterized, AtlasFull: st.AtlasFull, Skipped: st.Skipped, Unsupported: st.Unsupported}, nil
	})
	return rep.Lines(), err
}

// runSoftMipmaps draws the frames of the mipmap issue with shmwindow into the window's IOSurfaces, as newSoftWindowRenderer of the
// engine does, one frame each, and reads the renderer's cache after each.
func (h *handler) runSoftMipmaps() ([]string, error) {
	target, ok := h.w.(gpu.PixelTarget)
	if !ok {
		return nil, errors.New(tagIssueAppNoPixels, "the window of the iOS platform is not a gpu.PixelTarget")
	}
	r := shmwindow.NewRenderer(func(gpu.SurfaceHandle) (gpu.PixelTarget, bool) { return target, true })
	defer func() { _ = r.Close() }()
	s, err := r.Attach(h.w.NativeSurface())
	if err != nil {
		return nil, err
	}
	defer s.Destroy()
	rep, err := issues.RunSoftMipmaps(func(scene *ui.Scene, w, hgt int) (*image.RGBA, issues.SoftMipmapsStats, error) {
		img, err := r.RenderCapture(s, scene, ui.Size{Width: float64(w), Height: float64(hgt)}, 1, true)
		if err != nil {
			return nil, issues.SoftMipmapsStats{}, err
		}
		st := r.MipmapStats()
		return img, issues.SoftMipmapsStats{Built: st.Built, Chains: st.Chains}, nil
	})
	return rep.Lines(), err
}

// offscreenSwapchain is a swap chain that is one BGRA texture: Acquire returns it, Present does nothing. The frames of the atlas
// issue are larger than the phone's screen, and the renderer reads each one back from the texture.
type offscreenSwapchain struct {
	d    *metal.Device
	tex  explicit.Texture
	w, h int
}

func (s *offscreenSwapchain) Configure(w, h int) error {
	if s.tex != nil && s.w == w && s.h == h {
		return nil
	}
	s.Destroy()
	tex, err := s.d.NewTexture(explicit.TextureDesc{Width: w, Height: h, Format: explicit.TextureFormatBGRA8Unorm, MipLevels: 1,
		Usage: explicit.TextureRenderTarget | explicit.TextureSampled | explicit.TextureCopySource})
	if err != nil {
		return err
	}
	s.tex, s.w, s.h = tex, w, h
	return nil
}
func (s *offscreenSwapchain) PreRotation() explicit.Rotation     { return explicit.Rotation0 }
func (s *offscreenSwapchain) Stale() bool                        { return false }
func (s *offscreenSwapchain) Acquire() (explicit.Texture, error) { return s.tex, nil }
func (s *offscreenSwapchain) Present([]image.Rectangle) error    { return nil }
func (s *offscreenSwapchain) Destroy() {
	if s.tex != nil {
		s.tex.Destroy()
		s.tex = nil
	}
}

// offscreenDevice is a Metal device whose swap chains are offscreenSwapchains.
type offscreenDevice struct{ *metal.Device }

func (o offscreenDevice) NewSwapchain(gpu.SurfaceHandle) (explicit.Swapchain, error) {
	return &offscreenSwapchain{d: o.Device}, nil
}

func main() {
	p, err := ios.New(ios.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "issueapp:", err)
		os.Exit(1)
	}
	w, err := p.NewWindow(platform.WindowConfig{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "issueapp:", err)
		os.Exit(1)
	}
	go func() {
		for range time.Tick(100 * time.Millisecond) {
			p.Post(w.RequestFrame)
		}
	}()
	if err := p.Run(context.Background(), &handler{p: p, w: w}); err != nil {
		fmt.Fprintln(os.Stderr, "issueapp:", err)
		os.Exit(1)
	}
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagIssueAppIssueUnknown = "IssueAppIssueUnknown"
	tagIssueAppNoPixels     = "IssueAppNoPixels"
	tagIssueAppNotMetal     = "IssueAppNotMetal"
)
