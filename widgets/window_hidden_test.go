package widgets_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/ui"
	. "github.com/rm4n0s/glutter/widgets"
)

// hiddenCounter shows a number that only its state knows.
type hiddenCounter struct{ StatefulWidget }

func newHiddenCounter() *hiddenCounter {
	return &hiddenCounter{StatefulWidget: NewStatefulWidgetBase()}
}

func (c *hiddenCounter) CreateState() State { return &hiddenCounterState{} }

type hiddenCounterState struct {
	StateOf[*hiddenCounter]
	n int
}

func (s *hiddenCounterState) Build(BuildContext) Widget { return text("count " + strconv.Itoa(s.n)) }

func TestHidingAWindow(t *testing.T) {
	tests := []struct {
		name       string
		do         func(c *RegularWindowController)
		wantHidden bool
		// wantNotified is how many times the listeners heard of it.
		wantNotified int
		// wantAction is the last window action, or -1 for none.
		wantAction ui.WindowActionKind
	}{
		{"hide", func(c *RegularWindowController) { c.SetHidden(true) }, true, 1, -1},
		{"hide twice", func(c *RegularWindowController) { c.SetHidden(true); c.SetHidden(true) }, true, 1, -1},
		{"show again", func(c *RegularWindowController) { c.SetHidden(true); c.SetHidden(false) }, false, 2, -1},
		{"showing a window that is not hidden does nothing", func(c *RegularWindowController) { c.SetHidden(false) }, false, 0, -1},
		{"activate shows a hidden window first", func(c *RegularWindowController) { c.SetHidden(true); c.Activate() }, false, 2, ui.WindowActionActivate},
		{"unminimizing shows a hidden window", func(c *RegularWindowController) { c.SetHidden(true); c.SetMinimized(false) }, false, 2, ui.WindowActionActivate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, bc := windowApp(t)
			c, err := NewRegularWindowController(bc, ui.Size{Width: 400, Height: 300})
			if err != nil {
				t.Fatal(err)
			}
			withWindows(ts, text("main"), NewRegularWindow(c, text("second")))
			notified := 0
			c.AddListener(func() { notified++ })

			tt.do(c)

			w := ts.Windows()[0]
			if c.IsHidden() != tt.wantHidden || w.Hidden != tt.wantHidden || ts.WindowHidden(w.View) != tt.wantHidden {
				t.Errorf("IsHidden %v, platform hidden %v, want %v", c.IsHidden(), w.Hidden, tt.wantHidden)
			}
			if w.Destroyed || c.RootView().Destroyed() {
				t.Error("hiding destroyed the window")
			}
			if notified != tt.wantNotified {
				t.Errorf("the listeners were told %d times, want %d", notified, tt.wantNotified)
			}
			actions := ts.ViewActions(w.View)
			last := ui.WindowActionKind(-1)
			if len(actions) > 0 {
				last = actions[len(actions)-1].Kind
			}
			if last != tt.wantAction {
				t.Errorf("last action %v, want %v", last, tt.wantAction)
			}
		})
	}
}

func TestADestroyedWindowIsNotHidden(t *testing.T) {
	ts, bc := windowApp(t)
	c, err := NewRegularWindowController(bc, ui.Size{Width: 400, Height: 300})
	if err != nil {
		t.Fatal(err)
	}
	c.Destroy()
	c.SetHidden(true)
	if c.IsHidden() || ts.Windows()[0].Hidden {
		t.Error("a destroyed window was hidden")
	}
}

func TestAHiddenWindowKeepsItsWidgetsAndTheirState(t *testing.T) {
	ts, bc := windowApp(t)
	c, err := NewRegularWindowController(bc, ui.Size{Width: 400, Height: 300})
	if err != nil {
		t.Fatal(err)
	}
	withWindows(ts, text("main"), NewRegularWindow(c, newHiddenCounter()))
	state := ts.Element(gluttertest.ByType[*hiddenCounter]()).(*StatefulElement).State().(*hiddenCounterState)
	state.SetState(func() { state.n = 7 })
	ts.Pump()

	c.SetHidden(true)
	ts.Pump()
	c.SetHidden(false)
	ts.Pump()

	again := ts.Element(gluttertest.ByType[*hiddenCounter]()).(*StatefulElement).State().(*hiddenCounterState)
	if again != state || again.n != 7 {
		t.Errorf("the state was rebuilt: same %v, n = %d", again == state, again.n)
	}
	if !ts.Exists(gluttertest.ByText("count 7")) {
		t.Error("the window does not show what it showed before it was hidden")
	}
}

func TestHidingEveryWindowHidesTheApp(t *testing.T) {
	ts, bc := windowApp(t)
	ts.SetLifecycleState(ui.AppLifecycleStateResumed)
	owner := WidgetsBindingOf(bc).WindowingOwner()
	main, ok := owner.ImplicitWindowController()
	if !ok {
		t.Fatal("no controller for the first window")
	}
	second, err := NewRegularWindowController(bc, ui.Size{Width: 400, Height: 300})
	if err != nil {
		t.Fatal(err)
	}
	withWindows(ts, text("main"), NewRegularWindow(second, text("second")))
	scheduler := ts.Binding.Scheduler()
	steps := []struct {
		name       string
		do         func()
		want       ui.AppLifecycleState
		wantFrames bool
	}{
		{"one of two windows hidden", func() { second.SetHidden(true) }, ui.AppLifecycleStateResumed, true},
		{"both hidden", func() { main.SetHidden(true) }, ui.AppLifecycleStateHidden, false},
		{"one shown again", func() { second.Activate() }, ui.AppLifecycleStateResumed, true},
	}
	for _, s := range steps {
		s.do()
		if got := scheduler.LifecycleState(); got != s.want {
			t.Errorf("%s: lifecycle %v, want %v", s.name, got, s.want)
		}
		if got := scheduler.FramesEnabled(); got != s.wantFrames {
			t.Errorf("%s: frames enabled %v, want %v", s.name, got, s.wantFrames)
		}
	}
	// While every window is hidden a change asks for no frame; showing one does. The
	// frame that the window shown above asked for runs first: a frame that waits when
	// the last window is hidden comes only when one is shown again.
	ts.Pump()
	main.SetHidden(true)
	second.SetHidden(true)
	ts.Pump()
	scheduler.ScheduleFrame()
	if scheduler.HasScheduledFrame() {
		t.Error("a frame was scheduled while every window is hidden")
	}
	main.SetHidden(false)
	if !scheduler.HasScheduledFrame() {
		t.Error("showing a window did not schedule a frame")
	}
}

func TestExitingWithTheOnlyWindowHidden(t *testing.T) {
	tests := []struct {
		name string
		exit func(ts *gluttertest.Tester, b *WidgetsBinding) bool
	}{
		{"ExitApplication", func(ts *gluttertest.Tester, b *WidgetsBinding) bool {
			b.ExitApplication(ui.AppExitTypeRequired)
			return ts.ExitRequests() == 1
		}},
		{"a cancelable exit nobody objects to", func(ts *gluttertest.Tester, b *WidgetsBinding) bool {
			return b.ExitApplication(ui.AppExitTypeCancelable) == ui.AppExitResponseExit && ts.ExitRequests() == 1
		}},
		{"the platform closes the window", func(ts *gluttertest.Tester, _ *WidgetsBinding) bool {
			return ts.RequestWindowClose(ui.ImplicitViewID)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, bc := windowApp(t)
			b := WidgetsBindingOf(bc)
			c, _ := b.WindowingOwner().ImplicitWindowController()
			c.SetHidden(true)
			if !ts.WindowHidden(ui.ImplicitViewID) {
				t.Fatal("the first window is not hidden")
			}
			if !tt.exit(ts, b) {
				t.Error("the app did not exit")
			}
		})
	}
}

// hiddenLoop asks, in every frame that builds it, for the next one: a post-frame
// callback sets its state.
type hiddenLoop struct{ StatefulWidget }

func (l *hiddenLoop) CreateState() State { return &hiddenLoopState{} }

type hiddenLoopState struct {
	StateOf[*hiddenLoop]
	builds int
	// on is whether a build asks for the next one.
	on bool
}

func (s *hiddenLoopState) Build(bc BuildContext) Widget {
	s.builds++
	if s.on {
		WidgetsBindingOf(bc).Scheduler().AddPostFrameCallback(func(time.Duration) { s.SetState(func() {}) })
	}
	return text("builds")
}

// hiddenApp pumps the counter as the app, with the lifecycle of an app that has
// the focus, and returns the tester, the state of the counter and the controller
// of the first window.
func hiddenApp(t *testing.T) (*gluttertest.Tester, *hiddenCounterState, *RegularWindowController) {
	t.Helper()
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 800, Height: 600}})
	ts.PumpWidget(newHiddenCounter())
	ts.SetLifecycleState(ui.AppLifecycleStateResumed)
	main, ok := ts.Binding.WindowingOwner().ImplicitWindowController()
	if !ok {
		t.Fatal("no controller for the first window")
	}
	state := ts.Element(gluttertest.ByType[*hiddenCounter]()).(*StatefulElement).State().(*hiddenCounterState)
	return ts, state, main
}

func TestTheTreeIsBuiltWhileEveryWindowIsHidden(t *testing.T) {
	ts, state, main := hiddenApp(t)
	scheduler := ts.Binding.Scheduler()
	main.SetHidden(true)
	if scheduler.FramesEnabled() || scheduler.LifecycleState() != ui.AppLifecycleStateHidden {
		t.Fatalf("frames enabled %v, lifecycle %v: the app is not hidden", scheduler.FramesEnabled(), scheduler.LifecycleState())
	}
	ts.Pump()
	scenes := len(ts.Scenes())

	// An animation that waits for a frame, and what a frame runs at its end.
	ticks, after := 0, 0
	scheduler.ScheduleFrameCallback(func(time.Duration) { ticks++ })
	scheduler.AddPostFrameCallback(func(time.Duration) { after++ })
	state.SetState(func() { state.n = 7 })
	if scheduler.HasScheduledFrame() {
		t.Error("a frame of the platform was scheduled while every window is hidden")
	}
	ts.Pump()
	if !ts.Exists(gluttertest.ByText("count 7")) {
		t.Fatal("the tree was not built while the window is hidden")
	}
	if got := len(ts.Scenes()) - scenes; got != 1 {
		t.Errorf("%d scenes were rendered while hidden, want the one of the frame", got)
	}
	if after != 1 {
		t.Errorf("the post-frame callback ran %d times, want once", after)
	}
	if ticks != 0 {
		t.Error("an animation ran while every window is hidden")
	}
	if scheduler.SchedulerPhase().Name() != "idle" {
		t.Errorf("the scheduler is left in the phase %s", scheduler.SchedulerPhase().Name())
	}
	// Nothing more happens until something changes again.
	ts.Pump()
	if got := len(ts.Scenes()) - scenes; got != 1 {
		t.Errorf("%d scenes after a pump with nothing changed", got)
	}

	// The window is shown: the platform's frame runs the animation, and draws.
	main.SetHidden(false)
	if !scheduler.HasScheduledFrame() {
		t.Fatal("showing the window scheduled no frame")
	}
	ts.Pump()
	if ticks != 1 {
		t.Errorf("the animation ran %d times in the frame after the window was shown, want once", ticks)
	}
	if !ts.Exists(gluttertest.ByText("count 7")) {
		t.Error("the window does not show what was built while it was hidden")
	}
}

func TestNoFrameWithoutThePlatformUnlessTheAppHidItsWindows(t *testing.T) {
	tests := []struct {
		name string
		// hide puts the app in a state without frames.
		hide func(ts *gluttertest.Tester, bc BuildContext, main *RegularWindowController)
		// wantBuilt is whether a change is built there.
		wantBuilt bool
	}{
		{"the app hid its only window", func(_ *gluttertest.Tester, _ BuildContext, main *RegularWindowController) { main.SetHidden(true) }, true},
		{"the platform put the app in the background", func(ts *gluttertest.Tester, _ BuildContext, _ *RegularWindowController) {
			ts.SetLifecycleState(ui.AppLifecycleStateHidden)
		}, false},
		{"the platform paused the app", func(ts *gluttertest.Tester, _ BuildContext, _ *RegularWindowController) {
			ts.SetLifecycleState(ui.AppLifecycleStatePaused)
		}, false},
		{"the platform cannot hide a window, and put the app in the background", func(ts *gluttertest.Tester, _ BuildContext, main *RegularWindowController) {
			// Android and the web ignore the request: the controller was asked, and the
			// host says that the window is still on the screen.
			main.SetHidden(true)
			ts.Binding.PlatformDispatcher().SetWindowHidden(ui.ImplicitViewID, false)
			if !main.IsHidden() || ts.Binding.PlatformDispatcher().WindowHidden(ui.ImplicitViewID) {
				t.Fatalf("IsHidden %v, the host's window hidden %v", main.IsHidden(), ts.Binding.PlatformDispatcher().WindowHidden(ui.ImplicitViewID))
			}
			ts.SetLifecycleState(ui.AppLifecycleStateHidden)
		}, false},
		{"one window of two is hidden", func(ts *gluttertest.Tester, bc BuildContext, main *RegularWindowController) {
			second, err := NewRegularWindowController(bc, ui.Size{Width: 400, Height: 300})
			if err != nil {
				t.Fatal(err)
			}
			second.SetHidden(true)
			// The platform reports no frames for another reason; a window is still shown.
			ts.SetLifecycleState(ui.AppLifecycleStateHidden)
		}, false},
		{"a hidden window was destroyed and the other is shown", func(ts *gluttertest.Tester, bc BuildContext, main *RegularWindowController) {
			second, err := NewRegularWindowController(bc, ui.Size{Width: 400, Height: 300})
			if err != nil {
				t.Fatal(err)
			}
			second.SetHidden(true)
			second.Destroy()
			ts.SetLifecycleState(ui.AppLifecycleStateHidden)
		}, false},
		{"every window of two is hidden", func(_ *gluttertest.Tester, bc BuildContext, main *RegularWindowController) {
			second, err := NewRegularWindowController(bc, ui.Size{Width: 400, Height: 300})
			if err != nil {
				t.Fatal(err)
			}
			second.SetHidden(true)
			main.SetHidden(true)
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, state, main := hiddenApp(t)
			tt.hide(ts, state.Context(), main)
			if ts.Binding.Scheduler().FramesEnabled() {
				t.Fatal("frames are enabled")
			}
			ts.Pump()
			state.SetState(func() { state.n = 3 })
			ts.Pump()
			if got := ts.Exists(gluttertest.ByText("count 3")); got != tt.wantBuilt {
				t.Errorf("built %v, want %v", got, tt.wantBuilt)
			}
		})
	}
}

func TestAWindowThatWasNeverAskedForIsNotHidden(t *testing.T) {
	// The app never took the controller of its first window, so it cannot have hidden
	// it: a platform that reports the app hidden is believed, as in Flutter.
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 800, Height: 600}})
	ts.PumpWidget(newHiddenCounter())
	state := ts.Element(gluttertest.ByType[*hiddenCounter]()).(*StatefulElement).State().(*hiddenCounterState)
	second, err := NewRegularWindowController(state.Context(), ui.Size{Width: 400, Height: 300})
	if err != nil {
		t.Fatal(err)
	}
	second.SetHidden(true)
	ts.SetLifecycleState(ui.AppLifecycleStateHidden)
	ts.Pump()
	state.SetState(func() { state.n = 5 })
	ts.Pump()
	if ts.Exists(gluttertest.ByText("count 5")) {
		t.Error("the tree was built though the first window is on the screen")
	}
}

func TestAFrameThatAsksForTheNextOneWhileHiddenIsPaced(t *testing.T) {
	ts := gluttertest.New(t, gluttertest.Opts{Size: ui.Size{Width: 800, Height: 600}})
	ts.PumpWidget(&hiddenLoop{StatefulWidget: NewStatefulWidgetBase()})
	ts.SetLifecycleState(ui.AppLifecycleStateResumed)
	main, ok := ts.Binding.WindowingOwner().ImplicitWindowController()
	if !ok {
		t.Fatal("no controller for the first window")
	}
	state := ts.Element(gluttertest.ByType[*hiddenLoop]()).(*StatefulElement).State().(*hiddenLoopState)
	main.SetHidden(true)
	ts.Pump()
	start := state.builds
	state.SetState(func() { state.on = true })
	// The first frame comes at once; the one it asks for comes a frame later, however
	// often the UI thread turns meanwhile.
	for range 5 {
		ts.Pump()
	}
	if got := state.builds - start; got != 1 {
		t.Fatalf("%d builds before a frame's time passed, want 1", got)
	}
	steps := []struct {
		advance time.Duration
		want    int
	}{
		{time.Second / 120, 1},
		{time.Second / 120, 2},
		{time.Second / 60, 3},
		{time.Second, 4}, // one frame, however long the wait was
	}
	for i, s := range steps {
		ts.Pump(s.advance)
		if got := state.builds - start; got != s.want {
			t.Errorf("step %d: %d builds, want %d", i, got, s.want)
		}
	}
	// A window that is shown ends the pace of the hidden frames: its own frames follow.
	main.SetHidden(false)
	ts.Pump(time.Second / 60)
	shown := state.builds
	ts.Pump(time.Second / 60)
	if state.builds != shown+1 {
		t.Errorf("%d builds in a frame of the window that is shown again, want 1", state.builds-shown)
	}
}

func TestAWindowShownBeforeItsHiddenFrameRanIsDrawnByThePlatform(t *testing.T) {
	ts, state, main := hiddenApp(t)
	main.SetHidden(true)
	ts.Pump()
	scenes := len(ts.Scenes())
	state.SetState(func() { state.n = 9 })
	main.SetHidden(false)
	ts.Pump()
	if !ts.Exists(gluttertest.ByText("count 9")) {
		t.Fatal("the change is not shown")
	}
	if got := len(ts.Scenes()) - scenes; got != 1 {
		t.Errorf("%d scenes, want the one of the window's frame", got)
	}
}

func TestAFrameAskedForBeforeTheWindowWasHiddenIsBuiltWithoutThePlatform(t *testing.T) {
	// The state changes, and the window is hidden before the frame came: the platform
	// gives a hidden window no frame, and the element that is dirty already asks for no
	// other. The tree is built all the same, then and for every change after it.
	ts, state, main := hiddenApp(t)
	state.SetState(func() { state.n = 1 })
	if !ts.Binding.Scheduler().HasScheduledFrame() {
		t.Fatal("the change scheduled no frame")
	}
	main.SetHidden(true)
	ts.Pump()
	if !ts.Exists(gluttertest.ByText("count 1")) {
		t.Fatal("what changed before the window was hidden was not built")
	}
	state.SetState(func() { state.n = 2 })
	ts.Pump()
	if !ts.Exists(gluttertest.ByText("count 2")) {
		t.Fatal("what changed while the window is hidden was not built")
	}
	// The frame that was asked for comes when the window is shown.
	main.SetHidden(false)
	scenes := len(ts.Scenes())
	ts.Pump()
	if got := len(ts.Scenes()) - scenes; got != 1 {
		t.Errorf("%d scenes in the frame after the window was shown, want 1", got)
	}
}
