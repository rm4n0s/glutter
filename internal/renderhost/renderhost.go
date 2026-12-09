// Package renderhost builds a RendererBinding on a fake engine with one view,
// lays out and paints a render tree through the pipeline, and keeps the scenes
// that the view rendered. The rendering tests (internal/renderingtest) and the
// proof scenes that run a render tree (internal/proof) share it. It has no
// renderer: the caller turns a scene into pixels.
//
// Flutter: no counterpart (test/rendering/rendering_tester.dart)
package renderhost

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/gestures"
	"github.com/rm4n0s/glutter/internal/pads"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/rendering"
	"github.com/rm4n0s/glutter/scheduler"
	"github.com/rm4n0s/glutter/ui"
)

// Host is the fake engine: it remembers the scenes a view rendered and keeps
// the functions posted to the "UI thread" until the caller runs them.
type Host struct {
	// Pads is the manager of the gamepads of the fake app, or nil: the host implements pads.Host with it.
	Pads *pads.Manager
	// AudioService is the audio service of the fake app, or nil: the host implements platform.AudioHost with it.
	AudioService platform.Audio
	// SensorService is the motion sensors service of the fake app, or nil: the host implements platform.SensorsHost with it.
	SensorService platform.Sensors
	// PathService is the folders service of the fake app, or nil: the host implements platform.PathsHost with it.
	PathService platform.Paths
	// PrefService is the settings store of the fake app, or nil: the host implements platform.PrefsHost with it.
	PrefService platform.Prefs
	// SecretService is the secret store of the fake app, or nil: the host implements platform.SecretsHost with it.
	SecretService platform.Secrets
	// VideoService is the video player of the fake app, or nil: the host implements platform.VideoHost with it.
	VideoService platform.Video
	// Textures is the registry of the sources of frames of package video (and of the textures of package gpu, when the
	// tester has a GPU device), or nil: the host's VideoTextures. The engine's texture registry is one.
	Textures FrameRegistry
	// FontData are the font files that the host gives by family, as a page gives the files of the fonts that Glutter bundles
	// (step 83.2): a test on the web gets the Cupertino icons from here, where an app fetches them. The host implements
	// platform.FontDataHost with it.
	FontData map[string][]byte

	mu     sync.Mutex
	posted []func()
	// releaseHooks are the functions of AddReleaseHook.
	releaseHooks []func()
	scenes       []*ui.Scene
	Scheduled    int
	// ExitRequests counts the calls of RequestAppExit.
	ExitRequests int
	// DiscardScenes makes RenderView drop the scenes instead of keeping them, for
	// benchmarks that run many frames.
	//
	// Flutter: no counterpart
	DiscardScenes bool
	// RenderErr is returned by RenderView, to test a failing renderer.
	RenderErr error
	// SemanticsUpdates are the semantics updates that the view sent.
	SemanticsUpdates []*ui.SemanticsUpdate
	// SemanticsTreeEnabled is what the framework last said about producing a
	// semantics tree.
	SemanticsTreeEnabled bool
	// ActivatedCursors are the system cursors that the framework activated, in
	// order.
	ActivatedCursors []CursorActivation
	// Clipboard is the in-memory clipboard; HasClipboard says whether it holds
	// text. A test can set them to play another application.
	Clipboard    string
	HasClipboard bool
	// ClipboardPNG, ClipboardURIs and ClipboardHTML are the other formats of the
	// in-memory system clipboard; Primary is the in-memory primary selection.
	ClipboardPNG  []byte
	ClipboardURIs []string
	ClipboardHTML string
	Primary       ui.ClipboardContent
	// WindowActions are the actions that a title bar asked of the window, in order.
	WindowActions []ui.WindowAction
	// ViewActions are the same actions with the view they were for.
	ViewActions []ViewAction
	// TextInputStates are the states of the text field that the framework gave
	// to the input method, in order.
	TextInputStates []ui.TextInputState
	// Windows are the windows the framework asked for, in order, destroyed ones
	// included.
	Windows []*FakeWindow
	// CreateErr is returned by CreateWindow, to test a platform that cannot make
	// windows.
	CreateErr error
	// Drags are the drag and drop operations the framework started, in order.
	Drags []ui.DragRequest
	// DragErr is returned by StartDrag, to test a platform that cannot drag.
	DragErr error
	// Icons, ContentTypes and ScreenOn are what the framework set for each view: the
	// window icon, the content type hint, and whether the screen is kept on.
	Icons        map[ui.ViewID]ui.WindowIcon
	ContentTypes map[ui.ViewID]ui.ContentType
	ScreenOn     map[ui.ViewID]bool
	// HiddenViews says which views the framework hid, the implicit one included;
	// a view that was shown again is false.
	HiddenViews map[ui.ViewID]bool
	// ViewTitles are the last titles the framework set, for every view: the implicit
	// one too, which Windows does not list.
	ViewTitles map[ui.ViewID]string
	// OnHiddenChanged, when set, is called after the framework hid or showed a
	// window, without the lock: the tester gives the app its lifecycle from it.
	OnHiddenChanged func()
	// ParentHandle is the handle of a view for the portals; the default is
	// "test:" and the view ID. ActivationTokenValue is the activation token; the
	// default is "test-token". Both are called on the thread that runs the posted
	// functions.
	ParentHandle         func(view ui.ViewID) string
	ActivationTokenValue string
	// AppIDValue is the application ID of the app; the default is empty.
	AppIDValue string
	// KeepScreenOnErr is returned by KeepScreenOn, to test a platform that cannot
	// keep the screen on.
	KeepScreenOnErr error
	// FocusEvents are the focus changes the framework asked the platform for, in
	// order.
	FocusEvents []ui.ViewFocusEvent
	// LockPointerErr is returned by LockPointer, to test a platform that cannot lock the
	// pointer or refuses.
	LockPointerErr error
	// LockedViews says which views the framework locked the pointer to; a view that was
	// unlocked is false.
	LockedViews map[ui.ViewID]bool
	// PointerLocks counts the calls of LockPointer that succeeded, and PointerUnlocks the
	// calls of UnlockPointer.
	PointerLocks, PointerUnlocks int
	// NoMenuBar makes the host a platform without a menu bar: SetPlatformMenus reports false and
	// keeps nothing.
	NoMenuBar bool
	// PlatformMenus are the menus that the framework last set in the menu bar, MenuSets counts the
	// calls of SetPlatformMenus, and MenuHandler is the handler of the last call.
	PlatformMenus []ui.PlatformMenuItemData
	MenuSets      int
	MenuHandler   ui.PlatformMenuHandler

	nextView ui.ViewID
	byView   map[ui.ViewID][]*ui.Scene
}

// FakeWindow is a window the framework asked the fake engine for.
type FakeWindow struct {
	// View is the view of the window.
	View ui.ViewID
	// Spec is what the framework asked for.
	Spec ui.WindowSpec
	// Title is the last title set; the spec's until then.
	Title string
	// Size is the last size asked for; the spec's until then.
	Size ui.Size
	// Min and Max are the last limits set; the spec's until then.
	Min, Max ui.Size
	// Destroyed is whether the framework destroyed the window.
	Destroyed bool
	// Hidden is whether the framework hid the window.
	Hidden bool
}

// CreateWindow records the window and gives it the next view ID, after the
// implicit one. The view starts at the size asked for, or 800x600.
func (h *Host) CreateWindow(spec ui.WindowSpec) (ui.ViewID, ui.ViewConfiguration, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.CreateErr != nil {
		return 0, ui.ViewConfiguration{}, h.CreateErr
	}
	if err := spec.Icon.Validate(); err != nil {
		return 0, ui.ViewConfiguration{}, err
	}
	h.nextView++
	size := spec.Size
	if size == (ui.Size{}) {
		size = ui.Size{Width: 800, Height: 600}
	}
	h.Windows = append(h.Windows, &FakeWindow{View: h.nextView, Spec: spec, Title: spec.Title, Size: size, Min: spec.MinSize, Max: spec.MaxSize})
	return h.nextView, ui.ViewConfiguration{PhysicalSize: size, DevicePixelRatio: 1}, nil
}

// window finds the window of the view.
func (h *Host) window(view ui.ViewID) *FakeWindow {
	for _, w := range h.Windows {
		if w.View == view {
			return w
		}
	}
	return nil
}

// DestroyWindow marks the window destroyed.
func (h *Host) DestroyWindow(view ui.ViewID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w := h.window(view); w != nil {
		w.Destroyed = true
	}
}

// SetWindowTitle keeps the title.
func (h *Host) SetWindowTitle(view ui.ViewID, title string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ViewTitles == nil {
		h.ViewTitles = map[ui.ViewID]string{}
	}
	h.ViewTitles[view] = title
	if w := h.window(view); w != nil {
		w.Title = title
	}
}

// SetWindowSize keeps the size.
func (h *Host) SetWindowSize(view ui.ViewID, size ui.Size) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w := h.window(view); w != nil {
		w.Size = size
	}
}

// SetWindowConstraints keeps the limits.
func (h *Host) SetWindowConstraints(view ui.ViewID, min, max ui.Size) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if w := h.window(view); w != nil {
		w.Min, w.Max = min, max
	}
}

// WindowHidden is whether the framework hid the window of the view
// (ui.PlatformDispatcher.WindowHidden).
func (h *Host) WindowHidden(view ui.ViewID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.HiddenViews[view]
}

// SetWindowHidden keeps whether the window of the view is hidden, for the windows
// the framework made and for the implicit one.
func (h *Host) SetWindowHidden(view ui.ViewID, hidden bool) {
	h.mu.Lock()
	if h.HiddenViews == nil {
		h.HiddenViews = map[ui.ViewID]bool{}
	}
	h.HiddenViews[view] = hidden
	if w := h.window(view); w != nil {
		w.Hidden = hidden
	}
	changed := h.OnHiddenChanged
	h.mu.Unlock()
	if changed != nil {
		changed()
	}
}

// RequestViewFocus keeps the request.
func (h *Host) RequestViewFocus(view ui.ViewID, state ui.ViewFocusState, direction ui.ViewFocusDirection) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.FocusEvents = append(h.FocusEvents, ui.ViewFocusEvent{ViewID: view, State: state, Direction: direction})
}

// ScenesOf are the scenes that the view rendered so far.
func (h *Host) ScenesOf(view ui.ViewID) []*ui.Scene {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]*ui.Scene(nil), h.byView[view]...)
}

// SetTextInput keeps the state.
func (h *Host) SetTextInput(state ui.TextInputState) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.TextInputStates = append(h.TextInputStates, state)
}

// Lock and Unlock guard the fields of the host that tests set.
func (h *Host) Lock() { h.mu.Lock() }

// Unlock ends what Lock began.
func (h *Host) Unlock() { h.mu.Unlock() }

// SetClipboardText keeps the text. done is posted, like the engine's results.
func (h *Host) SetClipboardText(_ context.Context, text string, done func(error)) {
	h.mu.Lock()
	h.Clipboard, h.HasClipboard, h.ClipboardPNG, h.ClipboardURIs, h.ClipboardHTML = text, true, nil, nil, ""
	h.mu.Unlock()
	if done != nil {
		h.Post(func() { done(nil) })
	}
}

// GetClipboardText posts the text that was kept.
func (h *Host) GetClipboardText(ctx context.Context, done func(string, bool, error)) {
	h.mu.Lock()
	text, ok := h.Clipboard, h.HasClipboard
	h.mu.Unlock()
	h.Post(func() { done(text, ok, ctx.Err()) })
}

// SetClipboard keeps the content on the selection of the kind. done is posted.
func (h *Host) SetClipboard(_ context.Context, kind ui.ClipboardKind, content ui.ClipboardContent, done func(error)) {
	h.mu.Lock()
	if kind == ui.ClipboardKindPrimary {
		h.Primary = content
	} else {
		h.Clipboard, h.HasClipboard, h.ClipboardPNG, h.ClipboardURIs, h.ClipboardHTML = content.Text, content.HasText, content.PNG, content.URIs, content.HTML
	}
	h.mu.Unlock()
	if done != nil {
		h.Post(func() { done(nil) })
	}
}

// GetClipboard posts the content that was kept, in the format.
func (h *Host) GetClipboard(ctx context.Context, kind ui.ClipboardKind, format string, done func(ui.ClipboardContent, error)) {
	h.mu.Lock()
	content := h.Primary
	if kind != ui.ClipboardKindPrimary {
		content = ui.ClipboardContent{Text: h.Clipboard, HasText: h.HasClipboard, PNG: h.ClipboardPNG, URIs: h.ClipboardURIs, HTML: h.ClipboardHTML}
	}
	h.mu.Unlock()
	var out ui.ClipboardContent
	switch format {
	case ui.ClipboardFormatText:
		out.Text, out.HasText = content.Text, content.HasText
	case ui.ClipboardFormatPNG:
		out.PNG = content.PNG
	case ui.ClipboardFormatURIList:
		out.URIs = content.URIs
	case ui.ClipboardFormatHTML:
		out.HTML = content.HTML
	}
	h.Post(func() { done(out, ctx.Err()) })
}

// StartDrag records the drag; it fails with DragErr when that is set.
func (h *Host) StartDrag(_ ui.ViewID, request ui.DragRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.DragErr != nil {
		return h.DragErr
	}
	h.Drags = append(h.Drags, request)
	return nil
}

// SetWindowIcon keeps the icon of the view.
func (h *Host) SetWindowIcon(view ui.ViewID, icon ui.WindowIcon) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.Icons == nil {
		h.Icons = map[ui.ViewID]ui.WindowIcon{}
	}
	h.Icons[view] = icon
	return nil
}

// SetWindowContentType keeps the content type of the view.
func (h *Host) SetWindowContentType(view ui.ViewID, contentType ui.ContentType) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ContentTypes == nil {
		h.ContentTypes = map[ui.ViewID]ui.ContentType{}
	}
	h.ContentTypes[view] = contentType
}

// SetPlatformMenus keeps the menus and the handler, as a platform with a menu bar does
// (ui.PlatformMenuHost); with NoMenuBar it does nothing and reports false.
func (h *Host) SetPlatformMenus(menus []ui.PlatformMenuItemData, handler ui.PlatformMenuHandler) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.NoMenuBar {
		return false
	}
	h.PlatformMenus, h.MenuHandler = menus, handler
	h.MenuSets++
	return true
}

// LockPointer keeps the lock of the view; it fails with LockPointerErr when that is set
// (ui.PointerLockHost).
func (h *Host) LockPointer(view ui.ViewID) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.LockPointerErr != nil {
		return h.LockPointerErr
	}
	if h.LockedViews == nil {
		h.LockedViews = map[ui.ViewID]bool{}
	}
	h.LockedViews[view] = true
	h.PointerLocks++
	return nil
}

// UnlockPointer ends the lock of the view (ui.PointerLockHost).
func (h *Host) UnlockPointer(view ui.ViewID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.LockedViews[view] {
		h.LockedViews[view] = false
	}
	h.PointerUnlocks++
}

// KeepScreenOn keeps the request of the view; it fails with KeepScreenOnErr when
// that is set.
func (h *Host) KeepScreenOn(view ui.ViewID, on bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.KeepScreenOnErr != nil {
		return h.KeepScreenOnErr
	}
	if h.ScreenOn == nil {
		h.ScreenOn = map[ui.ViewID]bool{}
	}
	h.ScreenOn[view] = on
	return nil
}

// PortalParentHandle answers with the handle of the view, posted.
func (h *Host) PortalParentHandle(view ui.ViewID, done func(handle string)) {
	h.mu.Lock()
	f := h.ParentHandle
	h.mu.Unlock()
	handle := "test:" + strconv.Itoa(int(view))
	if f != nil {
		handle = f(view)
	}
	h.Post(func() { done(handle) })
}

// ActivationToken answers with the token, posted.
func (h *Host) ActivationToken(_ ui.ViewID, done func(token string)) {
	h.mu.Lock()
	token := h.ActivationTokenValue
	h.mu.Unlock()
	if token == "" {
		token = "test-token"
	}
	h.Post(func() { done(token) })
}

// AppID is the application ID that the test set.
func (h *Host) AppID() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.AppIDValue
}

// PerformWindowAction keeps the action.
func (h *Host) PerformWindowAction(view ui.ViewID, action ui.WindowAction) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.WindowActions = append(h.WindowActions, action)
	h.ViewActions = append(h.ViewActions, ViewAction{View: view, Action: action})
}

// ViewAction is an action of a title bar and the view it was for.
type ViewAction struct {
	// View is the view of the window.
	View ui.ViewID
	// Action is what was asked.
	Action ui.WindowAction
}

// CursorActivation is one call of ActivateSystemCursor.
type CursorActivation struct {
	// Device is the pointer device the cursor is for.
	Device int
	// Kind is the kind of the system cursor, such as "click".
	Kind string
}

// ActivateSystemCursor keeps the activation.
func (h *Host) ActivateSystemCursor(device int, kind string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ActivatedCursors = append(h.ActivatedCursors, CursorActivation{device, kind})
}

// UpdateSemantics keeps the update.
func (h *Host) UpdateSemantics(_ ui.ViewID, update *ui.SemanticsUpdate) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.SemanticsUpdates = append(h.SemanticsUpdates, update)
}

// SetSemanticsTreeEnabled keeps the flag.
func (h *Host) SetSemanticsTreeEnabled(enabled bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.SemanticsTreeEnabled = enabled
}

// ScheduleFrame counts the frames asked for.
func (h *Host) ScheduleFrame() { h.mu.Lock(); h.Scheduled++; h.mu.Unlock() }

// RenderView keeps the scene.
func (h *Host) RenderView(view ui.ViewID, scene *ui.Scene) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.DiscardScenes {
		return h.RenderErr
	}
	h.scenes = append(h.scenes, scene)
	if h.byView == nil {
		h.byView = map[ui.ViewID][]*ui.Scene{}
	}
	h.byView[view] = append(h.byView[view], scene)
	return h.RenderErr
}

// RequestAppExit counts the requests.
func (h *Host) RequestAppExit() { h.mu.Lock(); h.ExitRequests++; h.mu.Unlock() }

// PadManager implements pads.Host: the manager of the gamepads of the fake app, nil when the test has none.
func (h *Host) PadManager() *pads.Manager { return h.Pads }

// UsePads implements pads.Host: it wakes the manager of the fake app, as the engine's does.
func (h *Host) UsePads() {
	if h.Pads != nil {
		_ = h.Pads.Wake() // a fake service starts without failing
	}
}

// Audio implements platform.AudioHost: the audio service of the fake app, nil when the test has none.
func (h *Host) Audio() platform.Audio { return h.AudioService }

// Sensors implements platform.SensorsHost: the motion sensors service of the fake app, nil when the test has none.
func (h *Host) Sensors() platform.Sensors { return h.SensorService }

// Paths implements platform.PathsHost: the folders service of the fake app, nil when the test has none.
func (h *Host) Paths() platform.Paths { return h.PathService }

// Prefs implements platform.PrefsHost: the settings store of the fake app, nil when the test has none.
func (h *Host) Prefs() platform.Prefs { return h.PrefService }

// Secrets implements platform.SecretsHost: the secret store of the fake app, nil when the test has none.
func (h *Host) Secrets() platform.Secrets { return h.SecretService }

// FrameRegistry is a registry of sources of frames that a software render draws from (gpu.ExternalFrames), as
// explicit.TextureRegistry is; an interface, so that this package does not import a renderer.
//
// Flutter: no counterpart
type FrameRegistry interface {
	platform.VideoTextures
	// ExternalFrame returns the newest frame of the source with the id.
	ExternalFrame(id int64) (*ui.Image, bool)
	// Version is a number that changes with each new frame of the source with the id.
	Version(id int64) uint64
	// FrameSources is the number of registered sources.
	FrameSources() int
}

// Video implements platform.VideoHost.
func (h *Host) Video() platform.Video { return h.VideoService }

// VideoTextures implements platform.VideoHost.
func (h *Host) VideoTextures() platform.VideoTextures {
	if h.Textures == nil {
		return nil
	}
	return h.Textures
}

// BundledFontData implements platform.FontDataHost: the file of FontData for the family, or nil.
func (h *Host) BundledFontData(family string) []byte { return h.FontData[family] }

// AddReleaseHook implements platform.AudioHost and platform.SensorsHost: fn runs when RunReleaseHooks does, as the engine's runs when the app ends.
func (h *Host) AddReleaseHook(fn func()) {
	h.mu.Lock()
	h.releaseHooks = append(h.releaseHooks, fn)
	h.mu.Unlock()
}

// RunReleaseHooks runs the functions of AddReleaseHook once, the way the engine does when the app ends.
func (h *Host) RunReleaseHooks() {
	h.mu.Lock()
	hooks := h.releaseHooks
	h.releaseHooks = nil
	h.mu.Unlock()
	for _, fn := range hooks {
		fn()
	}
}

// Post keeps the function.
func (h *Host) Post(fn func()) { h.mu.Lock(); h.posted = append(h.posted, fn); h.mu.Unlock() }

// RunPosted runs what was posted, including what that posts.
func (h *Host) RunPosted() int {
	n := 0
	for {
		h.mu.Lock()
		if len(h.posted) == 0 {
			h.mu.Unlock()
			return n
		}
		fn := h.posted[0]
		h.posted = h.posted[1:]
		h.mu.Unlock()
		fn()
		n++
	}
}

// Opts are the optional parameters of New.
type Opts struct {
	// Size is the size of the view in physical pixels; the default is 800x600.
	Size ui.Size
	// DevicePixelRatio defaults to 1.
	DevicePixelRatio float64
	// Debug are the debug flags; the default is a fresh set.
	Debug *rendering.DebugOptions
	// TextEngine lays out the text; the default is none.
	TextEngine ui.ParagraphFactory
	// ReportError gets the errors that the binding reports.
	ReportError func(error)
}

// Stack is a rendering binding on a fake engine, with one view.
type Stack struct {
	Host       *Host
	Dispatcher *ui.PlatformDispatcher
	Scheduler  *scheduler.SchedulerBinding
	Gestures   *gestures.GestureBinding
	Binding    *rendering.RendererBinding
	View       *ui.View
	RenderView *rendering.RenderView
	Owner      *rendering.PipelineOwner

	raw time.Duration
}

// New creates the stack with the render view attached to the binding's root
// pipeline owner, ready for SetRoot.
func New(opts ...Opts) *Stack {
	var o Opts
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.Size == (ui.Size{}) {
		o.Size = ui.Size{Width: 800, Height: 600}
	}
	if o.DevicePixelRatio == 0 {
		o.DevicePixelRatio = 1
	}
	s := &Stack{Host: &Host{}}
	s.Dispatcher = ui.NewPlatformDispatcher(s.Host)
	if o.TextEngine != nil {
		s.Dispatcher.SetTextEngine(o.TextEngine)
	}
	s.Scheduler = scheduler.NewSchedulerBinding(s.Dispatcher)
	s.Gestures = gestures.NewGestureBinding(s.Dispatcher, s.Scheduler)
	s.Binding = rendering.NewRendererBinding(s.Dispatcher, s.Scheduler, s.Gestures, rendering.RendererBindingOpts{
		Debug:       o.Debug,
		ReportError: o.ReportError,
	})
	s.View = s.Dispatcher.AddView(ui.ImplicitViewID, ui.ViewConfiguration{PhysicalSize: o.Size, DevicePixelRatio: o.DevicePixelRatio})
	s.RenderView = rendering.NewRenderView(s.View)
	s.Owner = rendering.NewViewPipelineOwner()
	s.Binding.RootPipelineOwner().AdoptChild(s.Owner)
	s.Owner.SetRootNode(s.RenderView)
	s.Binding.AddRenderView(s.RenderView)
	s.RenderView.PrepareInitialFrame()
	return s
}

// SetRoot makes the box the child of the render view.
func (s *Stack) SetRoot(box rendering.Box) { s.RenderView.SetChild(box) }

// Pump runs one frame: layout, compositing bits, paint and composite.
func (s *Stack) Pump() {
	s.raw += 16 * time.Millisecond
	s.Scheduler.HandleBeginFrame(foundation.Some(s.raw))
	s.Scheduler.HandleDrawFrame()
}

// FlushPipeline runs layout, compositing bits and paint on the owner only, not
// the composite step.
func (s *Stack) FlushPipeline() {
	s.Owner.FlushLayout()
	s.Owner.FlushCompositingBits()
	s.Owner.FlushPaint()
}

// Scenes are the scenes that the view rendered so far.
func (s *Stack) Scenes() []*ui.Scene {
	s.Host.mu.Lock()
	defer s.Host.mu.Unlock()
	return append([]*ui.Scene(nil), s.Host.scenes...)
}

// LastScene is the scene of the last composited frame, or nil.
func (s *Stack) LastScene() *ui.Scene {
	sc := s.Scenes()
	if len(sc) == 0 {
		return nil
	}
	return sc[len(sc)-1]
}

// Scenes are the scenes that the views rendered so far.
func (h *Host) Scenes() []*ui.Scene {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]*ui.Scene(nil), h.scenes...)
}
