package viewrun_test

import (
	"context"
	"testing"
	"time"

	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/internal/issues"
	"github.com/rm4n0s/glutter/internal/issues/viewrun"
	"github.com/rm4n0s/glutter/ui"
	"github.com/rm4n0s/glutter/widgets"
)

// TestAViewKeepsDrawingWhenItsOverlaysComeAndGo runs the reproduction of step 68.1 in the test process, on the two
// recording devices. They draw nothing, so a pick that the view drew is answered with a miss; before the step the picks
// after the first child came were answered with PickUnavailable.
func TestAViewKeepsDrawingWhenItsOverlaysComeAndGo(t *testing.T) {
	for _, d := range []struct {
		name   string
		compat bool
	}{{"full device", false}, {"compatibility device", true}} {
		t.Run(d.name, func(t *testing.T) {
			ts := gluttertest.New(t, gluttertest.Opts{GPU: true, GPUCompatibility: d.compat})
			r, err := viewrun.New()
			if err != nil {
				t.Fatal(err)
			}
			ts.PumpWidget(widgets.NewDirectionality(ui.TextDirectionLTR, r.Widget()))
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			done := make(chan issues.ViewChildrenReport, 1)
			go func() { done <- r.Run(ctx, "test", 5*time.Second) }()
			var rep issues.ViewChildrenReport
			for running := true; running; {
				select {
				case rep = <-done:
					running = false
				default:
					ts.Pump(time.Second / 60)
					ts.GPUDevice().CompleteReads()
					time.Sleep(time.Millisecond)
				}
			}
			if got, want := len(rep.Steps), len(issues.ViewChildrenSteps()); got != want {
				t.Fatalf("%d steps ran, want %d", got, want)
			}
			for _, s := range rep.Steps {
				if s.Pick != issues.ViewChildrenMiss {
					t.Errorf("after the step %s the pick was answered with %q, want %q", s.Name, s.Pick, issues.ViewChildrenMiss)
				}
			}
		})
	}
}
