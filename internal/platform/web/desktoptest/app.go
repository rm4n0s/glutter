//go:build js && wasm

package main

import (
	"github.com/rm4n0s/glutter/internal/issues/hiddenrun"
	"github.com/rm4n0s/glutter/internal/issues/trayrun"
	m "github.com/rm4n0s/glutter/material"
	"time"
)

// probe is what the app tells the driver: the context of the page, from which package desktop is called.
type probe struct {
	// ready is closed after the first frame of the app, when its tree is laid out: a browser that
	// has just started gives its first animation frame late, and the input that came before it
	// would be handled before the first layout.
	ready chan struct{}
	// bc is a context below the View, and binding the widgets binding, whose UI thread runs the callbacks.
	bc      m.BuildContext
	binding *m.WidgetsBinding
}

// isUIThread says whether the caller runs on the UI goroutine.
func (p *probe) isUIThread() bool { return p.binding.UIThread().IsCurrent() }

func newProbe() *probe { return &probe{ready: make(chan struct{})} }

type page struct {
	m.StatelessWidget
	p *probe
	// r runs the reproduction of the issue "The tray's availability" beside the page, and h the one
	// of the issue "An app in the tray".
	r *trayrun.Runner
	h *hiddenrun.Runner
}

func (a *page) Build(bc m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Desktop test",
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       &home{StatefulWidget: m.NewStatefulWidgetBase(), p: a.p, r: a.r, h: a.h},
	})
}

type home struct {
	m.StatefulWidget
	p *probe
	r *trayrun.Runner
	h *hiddenrun.Runner
}

func (w *home) CreateState() m.State { return &homeState{} }

type homeState struct{ m.StateOf[*home] }

func (s *homeState) Build(bc m.BuildContext) m.Widget {
	p := s.Widget().p
	if p.bc == nil {
		p.bc = bc
		p.binding = m.WidgetsBindingOf(bc)
		p.binding.Scheduler().AddPostFrameCallback(func(time.Duration) { close(p.ready) })
	}
	return m.NewScaffold(m.ScaffoldOpts{Body: s.Widget().r.Wrap(s.Widget().h.Wrap(m.NewCenter(m.NewText("Desktop services"))))})
}
