package gluttertest

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/foundation"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/issues/hiddenrun"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// TestAnAppInTheTrayBuildsWhileItsWindowIsHidden is the issue "An app in the tray" (step 65.1) in
// the test process: the reproduction of internal/issues (hiddenrun: the window is asked to minimize
// and IsMinimized is read at once, the window is hidden, the state changes from a goroutine) on the
// fake desktop, as each desktop platform. The tree is built with the changed state while the window
// is hidden, and the tooltip and the menu of the tray have it (TestFakeDesktopTrayFollowsTheStateWhileTheWindowIsHidden
// reads them while the window is hidden). Before the step nothing was built
// until the window was shown, and the tray went on saying what it said when the window was hidden.
func TestAnAppInTheTrayBuildsWhileItsWindowIsHidden(t *testing.T) {
	for _, p := range []foundation.TargetPlatform{foundation.TargetPlatformLinux, foundation.TargetPlatformWindows, foundation.TargetPlatformMacOS} {
		t.Run(p.String(), func(t *testing.T) {
			ts := New(t, Opts{Size: ui.Size{Width: 400, Height: 300}})
			runAs(t, p)
			fd := ts.FakeDesktop()
			r := hiddenrun.New()
			ts.PumpWidget(widgets.NewDirectionality(ui.TextDirectionLTR, r.Wrap(widgets.NewText("main"))))
			// The window has the focus, as the window whose close button was just clicked.
			ts.SetWindowInfo(ts.View.ViewID(), ui.WindowInfo{Activated: true})
			done := make(chan issues.HiddenTrayReport, 1)
			go func() { done <- r.Run(context.Background(), "test-"+p.String(), issues.HiddenTrayYes, 5*time.Second) }()
			var rep issues.HiddenTrayReport
			deadline := time.After(60 * time.Second)
			for running := true; running; {
				select {
				case rep = <-done:
					running = false
				case <-deadline:
					t.Fatal("the reproduction did not end")
				default:
					ts.Pump()
					time.Sleep(time.Millisecond)
				}
			}
			t.Logf("%s", strings.Join(rep.Lines(), "\n"))
			for _, problem := range rep.Problems() {
				t.Error(problem)
			}
			if rep.Focused != issues.HiddenTrayYes {
				t.Errorf("the window had the focus: %q, want yes (the case of the issue)", rep.Focused)
			}
			// The icon of the tray says what the state is now.
			tip := func() string { return reflect.ValueOf(fd.TrayProperty("ToolTip")).Field(2).String() }
			fd.WaitFor("the tooltip of the tray", func() bool { return tip() == hiddenrun.After })
			if got, want := fd.TrayMenu(), []string{hiddenrun.After}; !reflect.DeepEqual(got, want) {
				t.Errorf("the menu of the tray is %q, want %q", got, want)
			}
		})
	}
}
