// Command android-prefs is a development example (step 80.2): it reads and writes settings with package prefs and logs what it found,
// so that the emulator test (TestAndroidPrefsKeepAcrossARestart) can check that they are kept across a restart of the app and that the
// settings a Flutter app wrote are read. It uses the public API only and runs on every platform.
//
// GLUTTER_PREFS_PHASE says what it does:
//
//	write  logs the settings that are there (a Flutter app's), writes one of each type, removes "fname", and logs "prefs written"
//	read   logs every setting and "prefs done"
//
// The log lines (the default logger's, so "INFO " comes first):
//
//	prefs found key=<key> value=<Go type>:<value>
//	prefs written err=<tag or none>
//	prefs done err=<tag or none>
//
// Run it on a device or the emulator with:
//
//	go run ./cmd/glutter-android run ./examples/dev/android-prefs
package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"slices"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/prefs"
)

func main() {
	err := m.RunApp(m.NewMaterialApp(m.MaterialAppOpts{
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       &page{StatefulWidget: m.NewStatefulWidgetBase()},
	}), m.RunAppOpts{AppID: "dev.glutter.androidprefs", Window: m.WindowConfig{Title: "Android prefs", Size: m.Size{Width: 480, Height: 640}}})
	if err != nil {
		log.Fatal(err)
	}
}

type page struct{ m.StatefulWidget }

func (p *page) CreateState() m.State { return &pageState{} }

type pageState struct {
	m.StateOf[*page]
	lines []string
}

func (s *pageState) InitState() {
	p := prefs.Async(s.Context())
	phase := os.Getenv("GLUTTER_PREFS_PHASE")
	var lines []string
	s.GoErr(func(ctx context.Context) error {
		all, err := p.GetAll(ctx)
		if err != nil {
			return err
		}
		keys := make([]string, 0, len(all))
		for k := range all {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			v := fmt.Sprintf("%T:%v", all[k], all[k])
			slog.Info("prefs found", "key", k, "value", v)
			lines = append(lines, k+" = "+v)
		}
		if phase != "write" {
			return nil
		}
		for _, err := range []error{p.SetBool(ctx, "flag", true), p.SetInt(ctx, "count", -42), p.SetDouble(ctx, "ratio", 1.0),
			p.SetString(ctx, "name", "Ünïcode \"quoted\""), p.SetStringList(ctx, "list", []string{"a", "b c"}), p.Remove(ctx, "fname")} {
			if err != nil {
				return err
			}
		}
		return nil
	}, func(err error) {
		msg := "prefs done"
		if phase == "write" {
			msg = "prefs written"
		}
		slog.Info(msg, "err", tagOf(err))
		s.SetState(func() { s.lines = lines })
	})
}

// tagOf is the tag of the error, "none" for no error.
func tagOf(err error) string {
	if err == nil {
		return "none"
	}
	if e, ok := errors.FromError(err); ok {
		return e.Tag
	}
	return "untagged"
}

func (s *pageState) Build(bc m.BuildContext) m.Widget {
	children := make([]m.Widget, 0, len(s.lines))
	for _, l := range s.lines {
		children = append(children, m.NewText(l))
	}
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("Settings")}),
		Body:   m.NewPadding(m.NewEdgeInsetsAll(16), m.NewColumn(children)),
	})
}
