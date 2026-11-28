//go:build darwin && !ios && glutter_display

package macos

import (
	"strings"
	"testing"

	"github.com/rm4n0s/glutter/internal/issues"
)

// TestDisplayHoversOnlyWhenThePointerMoves is the issue "A hover for a motion event that did not move
// the pointer" (step 58.1) through AppKit's mouse events: a window gets a mouseMoved: (a real NSEvent
// of type NSEventTypeMouseMoved, as the dev events make one, after the mouseEntered: of the first)
// at the first place of the reproduction and then at each place, most of them where the pointer
// already is, and the framework gets a hover only where the pointer went. The places of the
// reproduction are physical pixels; the events are at those places in the view's points (the
// window's backing scale factor divides them).
func TestDisplayHoversOnlyWhenThePointerMoves(t *testing.T) {
	h := &recorder{}
	runApp(t, Options{}, h, func(s *session) {
		w := inputWindow(s, h)
		h.takePointers()
		steps := issues.StillHoverSteps()
		at := func(p issues.StillHoverPoint) {
			s.onUI(func() { w.p.runDevPointer(DevEvent{Kind: "move", X: p.X / w.scale, Y: p.Y / w.scale}) })
		}
		at(steps[0])
		for _, p := range steps {
			at(p)
		}
		rep := issues.StillHoverReportOf(h.takePointers(), 1)
		for _, p := range rep.Problems() {
			t.Error(p)
		}
		if t.Failed() {
			t.Logf("the report (scale %g):\n%s", w.scale, strings.Join(rep.Lines(), "\n"))
		}
		s.onUI(w.Close)
	})
}
