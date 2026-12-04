//go:build js && wasm

package main

import (
	"context"
	"time"

	"github.com/rm4n0s/glutter/internal/issues/viewrun"
	m "github.com/rm4n0s/glutter/material"
)

// viewChildrenApp runs the reproduction of the issue view-children (internal/issues, step 68.1) in an app that the
// engine runs: a 3D view whose overlays and navigation come and go, with a pick after each change.
func viewChildrenApp() error {
	r, err := viewrun.New()
	if err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		rep := r.Run(ctx, "web", 20*time.Second)
		postResult(issueResult{Lines: rep.Lines(), Renderer: rep.Device})
	}()
	err = m.RunApp(m.NewMaterialApp(m.MaterialAppOpts{
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       m.NewScaffold(m.ScaffoldOpts{Body: r.Widget()}),
	}), m.RunAppOpts{Window: m.WindowConfig{Title: "GL web test"}})
	if err != nil {
		postResult(issueResult{Error: "RunApp: " + tagOf(err).Tag})
	}
	select {}
}
