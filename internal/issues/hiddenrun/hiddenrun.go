// Package hiddenrun runs the reproduction of the issue "An app in the tray" (internal/issues,
// HiddenTrayName; step 65.1) in an app: it asks for the window to be minimized and reads IsMinimized
// at once, shows the window again, hides it (RegularWindowController.SetHidden), changes the state
// of a widget from a goroutine, as an event of an app does, and waits for the tree to be built with
// the new state, which the tooltip of its SystemTray shows. The app of the Linux display tests, of the
// Wine test and of the emulator test (examples/dev/hiddentray) and the browser test's app
// (internal/platform/web/desktoptest) share it, so that each platform runs the same steps.
//
// It is plain Go with no OS tags and does not import testing: apps link it.
package hiddenrun

import (
	"context"
	"sync"
	"time"

	"github.com/rm4n0s/glutter/desktop"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// The two things that the tray of the reproduction says.
const (
	// Before is what the tray says until the state changes.
	Before = "connected"
	// After is what it says once the state changed, while the window is hidden.
	After = "connecting again"
)

// settle is the time that the platform is given to do what a window was asked for (to come back
// from being minimized, to leave the screen) before the next step.
const settle = 500 * time.Millisecond

// Runner is the reproduction in one app. Wrap goes around the app's content.
type Runner struct {
	ready chan struct{}
	// built is closed when the tree was built with the state After.
	built     chan struct{}
	builtOnce sync.Once

	mu    sync.Mutex
	state *probeState
}

// New makes a runner.
func New() *Runner {
	return &Runner{ready: make(chan struct{}), built: make(chan struct{})}
}

// Wrap returns a widget that builds child and, once Run asks for it, a SystemTray beside it (in a
// Stack, so that the tray's coming does not make the elements of child again) whose tooltip is the
// state that the reproduction changes.
func (r *Runner) Wrap(child widgets.Widget) widgets.Widget {
	return widgets.NewStack([]widgets.Widget{child, &probe{StatefulWidget: widgets.NewStatefulWidgetBase(), r: r}})
}

// onUI runs fn on the UI thread and waits for it; it says whether fn ran before ctx ended.
func onUI(ctx context.Context, b *widgets.WidgetsBinding, fn func()) bool {
	done := make(chan struct{})
	b.Post(func() {
		defer close(done)
		fn()
	})
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	}
}

// pause waits for the platform; it says whether ctx is still alive.
func pause(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// Run runs the reproduction and returns its report: platform and hides are the report's (what the
// runner calls the platform, and whether it hides windows). It waits for the app to be built, then
// does the steps of the issue, waiting at most wait for the build of the changed state. A step that
// could not run leaves its word of the report empty, which the check reports. It must not be called
// on the UI thread.
func (r *Runner) Run(ctx context.Context, platform, hides string, wait time.Duration) issues.HiddenTrayReport {
	rep := issues.HiddenTrayReport{Platform: platform, Hides: hides}
	select {
	case <-r.ready:
	case <-ctx.Done():
		return rep
	}
	r.mu.Lock()
	s := r.state
	r.mu.Unlock()
	b := s.binding
	// The tray of the app comes: on a platform without one it reports TrayUnavailable to the error
	// reporter of the binding, which is not the subject here.
	if !onUI(ctx, b, s.place) {
		return rep
	}

	// The window is asked to minimize, as an app does on a desktop without a tray, and the
	// controller is asked at once whether it is.
	var c *widgets.RegularWindowController
	ok := onUI(ctx, b, func() {
		var has bool
		if c, has = b.WindowingOwner().ImplicitWindowController(); !has {
			c = nil
			return
		}
		rep.Focused = issues.HiddenTrayWord(c.IsActivated())
		c.SetMinimized(true)
		rep.Minimized = issues.HiddenTrayWord(c.IsMinimized())
		c.SetMinimized(false)
	})
	if !ok || c == nil || !pause(ctx, settle) {
		return rep
	}

	// The window is hidden, as an app does when its user closes it and its icon is in the tray.
	if !onUI(ctx, b, func() { c.SetHidden(true) }) || !pause(ctx, settle) {
		return rep
	}
	if !onUI(ctx, b, func() {
		sched := b.Scheduler()
		rep.Hidden = issues.HiddenTrayWord(sched.LifecycleState() == ui.AppLifecycleStateHidden && !sched.FramesEnabled())
	}) {
		return rep
	}

	// Something happens in the app while its window is hidden: the state changes, from a goroutine.
	s.SetState(func() { s.text = After })
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-r.built:
		rep.Built = issues.HiddenTrayYes
	case <-timer.C:
		rep.Built = issues.HiddenTrayNo
	case <-ctx.Done():
		return rep
	}
	// The window comes back, as after a click on the icon.
	onUI(ctx, b, func() { c.SetHidden(false) })
	return rep
}

type probe struct {
	widgets.StatefulWidget
	r *Runner
}

func (w *probe) CreateState() widgets.State { return &probeState{text: Before} }

type probeState struct {
	widgets.StateOf[*probe]
	binding *widgets.WidgetsBinding
	// text is what the tray says.
	text string
	// placed is whether the tray is in the tree.
	placed bool
}

// place puts the tray in the tree; it runs on the UI thread.
func (s *probeState) place() {
	if s.Mounted() {
		s.SetState(func() { s.placed = true })
	}
}

func (s *probeState) InitState() {
	s.binding = widgets.WidgetsBindingOf(s.Context())
	r := s.Widget().r
	r.mu.Lock()
	first := r.state == nil
	r.state = s
	r.mu.Unlock()
	if first {
		close(r.ready)
	}
}

func (s *probeState) Build(widgets.BuildContext) widgets.Widget {
	if s.text == After {
		r := s.Widget().r
		r.builtOnce.Do(func() { close(r.built) })
	}
	if !s.placed {
		return widgets.NewSizedBoxShrink(nil)
	}
	return desktop.NewSystemTray(trayIcon(), nil, desktop.SystemTrayOpts{
		Tooltip: s.text,
		Menu:    []desktop.TrayMenuEntry{desktop.NewTrayMenuItem(s.text, nil, desktop.TrayMenuItemOpts{Disabled: true})},
	})
}

// trayIcon is a theme name and a picture of 16 pixels, which every platform's tray takes.
func trayIcon() ui.WindowIcon {
	const size = 16
	rgba := make([]byte, size*size*4)
	for i := 0; i < len(rgba); i += 4 {
		rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = 0x70, 0x40, 0xd0, 0xff
	}
	icon, err := desktop.TrayIconFromRGBA(size, rgba)
	if err != nil {
		// The length is right by construction; a theme name alone is still an icon.
		return ui.WindowIcon{Name: "dialog-information"}
	}
	icon.Name = "dialog-information"
	return icon
}
