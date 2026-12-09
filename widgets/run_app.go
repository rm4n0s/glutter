package widgets

import (
	"context"
	"io/fs"
	"log/slog"
	"os"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/internal/engine"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/internal/text"
	"github.com/rm4n0s/glutter/internal/text/layout"
	"github.com/rm4n0s/glutter/material/fonts"
	"github.com/rm4n0s/glutter/painting"
	"github.com/rm4n0s/glutter/services"
	"github.com/rm4n0s/glutter/ui"
)

// WindowState is the initial state of a window.
//
// Flutter: widgets/_window.dart WindowController
type WindowState int

// The values of WindowState.
const (
	// WindowStateUnspecified is the zero value and means WindowStateNormal.
	//
	// Flutter: no counterpart
	WindowStateUnspecified WindowState = iota
	// WindowStateNormal is a window that is neither maximized, minimized nor
	// fullscreen.
	//
	// Flutter: widgets/_window.dart WindowController.isMaximized
	WindowStateNormal
	// WindowStateMaximized is a maximized window.
	//
	// Flutter: widgets/_window.dart WindowController.isMaximized
	WindowStateMaximized
	// WindowStateMinimized is a minimized window.
	//
	// Flutter: widgets/_window.dart WindowController.isMinimized
	WindowStateMinimized
	// WindowStateFullscreen is a fullscreen window.
	//
	// Flutter: widgets/_window.dart WindowController.isFullscreen
	WindowStateFullscreen
)

// startState is the state that the platform creates a window in.
func (s WindowState) startState() ui.WindowStartState {
	switch s {
	case WindowStateMaximized:
		return ui.WindowStartStateMaximized
	case WindowStateMinimized:
		return ui.WindowStartStateMinimized
	case WindowStateFullscreen:
		return ui.WindowStartStateFullscreen
	}
	return ui.WindowStartStateNormal
}

// WindowConfig describes the first window of an app (RunAppOpts.Window). The
// zero value is a regular, resizable, decorated window of a size the platform
// chooses.
//
// Flutter: widgets/_window.dart WindowController
type WindowConfig struct {
	// Title is the title of the window; the default is "Glutter".
	Title string
	// Size is the initial size in logical pixels; zero lets the platform choose.
	Size ui.Size
	// MinSize is the smallest size in logical pixels; zero means no minimum.
	MinSize ui.Size
	// MaxSize is the largest size in logical pixels; zero means no maximum.
	MaxSize ui.Size
	// Resizable is whether the user can resize the window; the default is true.
	Resizable foundation.Opt[bool]
	// Decorated is whether the window has a title bar and borders; the default
	// is true.
	Decorated foundation.Opt[bool]
	// State is the initial state of the window.
	State WindowState
	// Decorations is how the title bar is made: DecorationsAuto, the default, uses
	// the compositor's, then libdecor's, then the WindowDecoration of the
	// framework; DecorationsApp leaves it to the app (SPEC §8.2).
	Decorations Decorations
	// Icon is the icon of the window: a name of the icon theme, pictures, or both.
	// Without one the compositor takes the icon from the app's .desktop file (SPEC §8.2).
	Icon ui.WindowIcon
	// ContentType tells the compositor what the window shows, so that it can pick
	// the refresh rate and the latency that suit it (SPEC §8.11).
	ContentType ui.ContentType
}

// Decorations is how the title bar of a window is made. The zero value is
// DecorationsAuto.
//
// Flutter: no counterpart
type Decorations int

// The values of Decorations.
const (
	// DecorationsAuto uses the title bar of the compositor, then libdecor's, then
	// the WindowDecoration of the framework.
	//
	// Flutter: no counterpart
	DecorationsAuto Decorations = iota
	// DecorationsApp skips the compositor's and libdecor's title bars: the app places
	// a WindowDecoration or a title bar of its own.
	//
	// Flutter: no counterpart
	DecorationsApp
)

// FontSource is a font file that RunApp loads before the first frame, under a
// family name (RunAppOpts.Fonts). Give either Data or Asset.
//
// Flutter: pubspec.yaml flutter: fonts: (family and asset)
type FontSource struct {
	// Family is the family name that TextStyle.FontFamily and FontFamilyFallback
	// use. When empty, the family name inside the font is used. Several sources
	// with the same family make a family of regular, bold and italic fonts: each
	// font tells its own weight and slant.
	Family string
	// Data is the content of a TrueType or OpenType file.
	Data []byte
	// Asset is the key of the file in RunAppOpts.Assets.
	Asset string
}

// RunAppOpts are the optional parameters of RunApp and RunWidget (SPEC §13).
//
// Flutter: widgets/binding.dart runApp
type RunAppOpts struct {
	// Assets is the file system the AssetBundle reads from; without it the
	// bundle finds nothing.
	Assets fs.FS
	// HTTPClient makes the requests of the network images and of the SVG
	// pictures of the network; nil for the platform's (net/http on the native
	// platforms, the browser's fetch on the web). painting/nethttp makes one of
	// an http.Client.
	HTTPClient painting.HTTPClient
	// AppID is the application ID: the Wayland app_id and the X11 WM_CLASS. It
	// must match the app's .desktop file.
	AppID string
	// Window is the config of the first window.
	Window WindowConfig
	// Fonts are loaded, in order, before the first frame, from bytes or from
	// Assets. A font that fails to load makes RunApp return the error
	// (FontSourceInvalid, AssetNotFound, FontDataInvalid...). More fonts can be
	// loaded later with PlatformDispatcher.LoadFontFromList or services.FontLoader.
	Fonts []FontSource
	// Backend, when not empty, is "wayland" or "x11" and overrides
	// GLUTTER_BACKEND.
	Backend string
	// Renderer, when not empty, is "auto" or the name of the renderer ("vulkan" or
	// "gles" on Linux), and overrides GLUTTER_RENDERER. Empty means "auto". A
	// renderer that is asked for by name never falls back; a name that is not a
	// renderer is RendererUnknown, and one that this OS or build lacks is
	// RendererUnavailable (SPEC §9.6).
	Renderer string
	// Gamepads is the gamepad mode: "auto" (the default), "ondemand" or "off". In "auto" a pad moves the focus of the app, as key
	// events, but the service only reads the pads until the app uses package gamepad, and nothing is written to a pad; "ondemand"
	// starts nothing until the app uses it; "off" never starts the service. GLUTTER_GAMEPADS overrides it. A value that is no
	// mode is GamepadsModeUnknown (SPEC §28.2).
	Gamepads string
	// ErrorReporter receives the errors the framework recovers from or reports
	// (SPEC §14.2). The default logs each one, as JSON, through Logger.
	ErrorReporter foundation.ErrorReporter
	// ErrorWidgetBuilder builds the widget that replaces a widget that panicked
	// in Build; the default is a red box with the message in debug builds and a
	// gray box in release builds.
	ErrorWidgetBuilder func(err error) Widget
	// Logger gets the log of the engine and of the default error reporter;
	// slog.Default() when nil.
	Logger *slog.Logger
	// Debug are the debug flags (SPEC §14.3); the default is a fresh set, all
	// off.
	Debug *DebugOptions
}

// RunApp runs the app: it opens the first window, shows the widget in it, and
// runs the event loop until the last window is closed or the app asks to exit.
// It must be called on the main goroutine (SPEC §8.4, §13). The widget is
// wrapped in a View for the window; use RunWidget to provide the View yourself.
// It is RunAppContext with context.Background().
//
// The failures of the environment come back as tagged errors (SPEC §14.1):
// NoDisplay, BackendUnknown, the platform's and the renderer's.
//
// Flutter: widgets/binding.dart runApp
func RunApp(app Widget, opts ...RunAppOpts) error {
	return run(context.Background(), app, true, firstOpts(opts), engine.Run)
}

// RunAppContext is RunApp that ends when ctx ends, so that a program can end its
// app from outside the widget tree, for example on a signal:
//
//	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
//
// When ctx ends the run ends as WidgetsBinding.ExitApplication with
// AppExitTypeRequired ends it: the observers and OnExitRequested are not asked,
// the windows, the renderer and the display are closed, and the function returns
// nil, not ctx.Err(). A ctx that has already ended returns nil before the
// display is opened, so no window appears. ctx is also the parent of the context
// of the binding's work (image loading, fonts). Glutter installs no signal
// handlers. On the web a page cannot close itself, but the run ends and the
// canvas is removed (SPEC §13).
//
// Deviation: Flutter's runApp has no context; the embedder ends the process (SPEC §12.10).
//
// Flutter: widgets/binding.dart runApp
func RunAppContext(ctx context.Context, app Widget, opts ...RunAppOpts) error {
	return run(ctx, app, true, firstOpts(opts), engine.Run)
}

// RunWidget is RunApp that does not wrap the widget in a View: the widget must
// be, or contain, a View. It is RunWidgetContext with context.Background().
//
// Flutter: widgets/binding.dart runWidget
func RunWidget(app Widget, opts ...RunAppOpts) error {
	return run(context.Background(), app, false, firstOpts(opts), engine.Run)
}

// RunWidgetContext is RunAppContext that does not wrap the widget in a View: the
// widget must be, or contain, a View.
//
// Deviation: Flutter's runWidget has no context; the embedder ends the process (SPEC §12.10).
//
// Flutter: widgets/binding.dart runWidget
func RunWidgetContext(ctx context.Context, app Widget, opts ...RunAppOpts) error {
	return run(ctx, app, false, firstOpts(opts), engine.Run)
}

// run is the body of the four Run functions. engineRun is engine.Run; a test gives
// its own to see the context the engine gets.
func run(parent context.Context, app Widget, wrap bool, o RunAppOpts, engineRun func(context.Context, engine.Config) error) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var binding *WidgetsBinding
	cfg := engine.Config{
		Backend:  o.Backend,
		Renderer: o.Renderer,
		Gamepads: o.Gamepads,
		Window:   o.platformWindow(),
		Logger:   o.Logger,
		Start: func(d *ui.PlatformDispatcher) error {
			d.SetTextEngine(systemTextEngine(ctx, o.Logger))
			if err := loadFontSources(ctx, d, o.Fonts, o.Assets); err != nil {
				return err
			}
			var err error
			binding, err = startApp(ctx, d, app, wrap, o)
			return err
		},
		// The widgets come down while the device is open: a state may release GPU resources in Dispose.
		Stop: func() {
			if binding != nil {
				binding.DetachRootWidget()
			}
		},
	}
	return engineRun(ctx, cfg)
}

// platformWindow translates the window config of the app into the platform's.
func (o RunAppOpts) platformWindow() platform.WindowConfig {
	w := o.Window
	title := w.Title
	if title == "" {
		title = "Glutter"
	}
	state := platform.WindowStateUnspecified
	switch w.State {
	case WindowStateNormal:
		state = platform.WindowStateNormal
	case WindowStateMaximized:
		state = platform.WindowStateMaximized
	case WindowStateMinimized:
		state = platform.WindowStateMinimized
	case WindowStateFullscreen:
		state = platform.WindowStateFullscreen
	}
	decorations := platform.DecorationsUnspecified // auto, unless GLUTTER_DECORATIONS says app
	if w.Decorations == DecorationsApp {
		decorations = platform.DecorationsApp
	}
	return platform.WindowConfig{Title: title, AppID: o.AppID, Size: w.Size, MinSize: w.MinSize, MaxSize: w.MaxSize,
		Resizable: w.Resizable, Decorated: w.Decorated, State: state, Decorations: decorations,
		Icon: w.Icon, ContentType: w.ContentType}
}

// startApp creates the widgets binding on the dispatcher and attaches the app:
// what RunApp does once the engine has the window.
func startApp(ctx context.Context, d *ui.PlatformDispatcher, app Widget, wrap bool, o RunAppOpts) (*WidgetsBinding, error) {
	po := painting.PaintingBindingOpts{HTTPClient: o.HTTPClient}
	if o.Assets != nil {
		po.AssetBundle = services.NewFSAssetBundle(o.Assets)
	}
	b := NewWidgetsBinding(ctx, d, WidgetsBindingOpts{
		Debug: o.Debug, ErrorReporter: o.ErrorReporter, ErrorWidgetBuilder: o.ErrorWidgetBuilder,
		Logger: o.Logger, Painting: po,
	})
	d.IsIdle = b.IsIdle
	b.debug.Rendering.ApplyPaintReuseEnv(os.Getenv)
	if wrap && d.ImplicitView() == nil {
		return nil, errors.New(tagImplicitViewMissing, "the platform did not provide the implicit view that RunApp shows the app in")
	}
	root := app
	if wrap {
		if o.Window.Decorations != DecorationsApp {
			// Shows a title bar when the window has none (SPEC §8.2); the app that
			// asked for DecorationsApp places its own.
			app = NewWindowDecoration(app)
		}
		app = b.WrapWithWindowScope(app)
		root = b.WrapWithDefaultView(app)
	}
	b.AttachRootWidget(root)
	return b, nil
}

// WrapWithWindowScope wraps the widget in a WindowScope for the controller of the
// implicit view, so that its descendants reach the first window with WindowScopeOf
// and a dialog can name it as its parent. RunApp does it for the app; the widget is
// returned as it is when there is no implicit view.
//
// Flutter: no counterpart
func (b *WidgetsBinding) WrapWithWindowScope(root Widget) Widget {
	controller, ok := b.WindowingOwner().ImplicitWindowController()
	if !ok {
		return root
	}
	return NewListenableBuilder(controller, func(_ BuildContext, child Widget) Widget {
		return NewWindowScope(controller, child)
	}, root)
}

// IsIdle is whether the app has nothing more to show: the root widget is
// attached, no frame is scheduled, no animation is running and no image is
// loading. The self-capture of GLUTTER_SCREENSHOT waits for it.
//
// Flutter: no counterpart
func (b *WidgetsBinding) IsIdle() bool {
	return b.rootElement != nil && !b.scheduler.HasScheduledFrame() && b.scheduler.TransientCallbackCount() == 0 &&
		b.painting.ImageCache().PendingImageCount() == 0
}

// systemTextEngine makes the text engine of an app: the bundled fonts and the
// fonts of the machine, as the engine's backend for the operating system finds them
// (fontconfig on Linux, with a scan of the font directories when it is not there).
func systemTextEngine(ctx context.Context, logger *slog.Logger) *layout.Engine {
	if logger == nil {
		logger = slog.Default()
	}
	c := text.NewCollection(text.CollectionOpts{Matcher: engine.SystemFontMatcher(ctx, logger), Mapper: engine.SystemFontMapper()})
	if foundation.IsWeb {
		// A web build keeps the bundled fonts beside app.wasm, and the loader fetches them while the program downloads (step
		// 83.2): the constant leaves the embedded fonts out of the program.
		for _, f := range engine.PageFonts() {
			if err := c.AddBundled(f.Family, f.Data); err != nil {
				logger.Error("a font of the page could not be registered", "family", f.Family, "err", err)
			}
		}
	} else if err := fonts.Register(c); err != nil {
		logger.Error("the bundled fonts could not be registered", "err", err)
	}
	return layout.NewEngine(ctx, c, layout.EngineOpts{OnFontError: func(err error) {
		logger.Warn("a font could not be loaded", "err", err)
	}})
}

// loadFontSources loads the fonts of RunAppOpts.Fonts into the text engine of the
// dispatcher, in order, and stops at the first failure.
func loadFontSources(ctx context.Context, d *ui.PlatformDispatcher, sources []FontSource, assets fs.FS) error {
	var bundle services.AssetBundle
	if assets != nil {
		bundle = services.NewFSAssetBundle(assets)
	}
	for i, src := range sources {
		loader := services.NewFontLoader(src.Family)
		switch {
		case src.Data != nil && src.Asset != "":
			return errors.New(tagFontSourceInvalid, "a font source has both Data and Asset", "family", src.Family, "index", i)
		case src.Data != nil:
			loader.AddFontBytes(src.Data)
		case src.Asset != "" && bundle == nil:
			return errors.New(tagFontSourceInvalid, "a font source names an Asset but RunAppOpts.Assets is not set", "family", src.Family, "asset", src.Asset, "index", i)
		case src.Asset != "":
			loader.AddFontAsset(bundle, src.Asset)
		default:
			return errors.New(tagFontSourceInvalid, "a font source has neither Data nor Asset", "family", src.Family, "index", i)
		}
		if err := loader.Load(ctx, d); err != nil {
			return err
		}
	}
	return nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagFontSourceInvalid = "FontSourceInvalid"
)
