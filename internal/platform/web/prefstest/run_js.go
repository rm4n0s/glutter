//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"syscall/js"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/web"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/prefs"
)

// observations is what the program posts as the result "prefs".
type observations struct {
	Mode string `json:"mode"`
	// Flutter is what prefs read of the values that shared_preferences_web wrote, on the first load.
	Flutter map[string]any `json:"flutter"`
	// Read is every setting after the page was loaded again, and Stored the text of each in localStorage.
	Read   map[string]any    `json:"read"`
	Stored map[string]string `json:"stored"`
	// Errors are the tag and the route of each failing call (refused), by the call.
	Errors map[string][2]string `json:"errors"`
	Fail   string               `json:"fail"`
}

func main() {
	contexts := make(chan m.BuildContext, 1)
	go func() {
		o := &observations{Mode: os.Getenv("GLUTTER_PREFS_MODE"), Errors: map[string][2]string{}}
		select {
		case bc := <-contexts:
			run(prefs.Async(bc), o)
		case <-time.After(30 * time.Second):
			o.Fail = "the app did not build"
		}
		if o.Mode != "keep" || os.Getenv("GLUTTER_PREFS_PHASE") == "read" || o.Fail != "" {
			postResult("prefs", o)
		}
	}()
	app := m.NewBuilder(func(bc m.BuildContext) m.Widget {
		select {
		case contexts <- bc:
		default:
		}
		return m.NewDirectionality(m.TextDirectionLTR, m.NewText("prefs"))
	})
	if err := m.RunApp(app, m.RunAppOpts{AppID: "dev.glutter.prefstest", Window: m.WindowConfig{Title: "Prefs test"}}); err != nil {
		log.Fatal(err)
	}
}

func run(p *prefs.SharedPreferencesAsync, o *observations) {
	ctx := context.Background()
	ls := js.Global().Get("localStorage")
	switch o.Mode {
	case "keep":
		if os.Getenv("GLUTTER_PREFS_PHASE") == "read" {
			all, err := p.GetAll(ctx)
			if err != nil {
				o.Fail = err.Error()
				return
			}
			o.Read = all
			o.Stored = map[string]string{}
			for i := range ls.Get("length").Int() {
				k := ls.Call("key", i).String()
				o.Stored[k] = ls.Call("getItem", k).String()
			}
			return
		}
		ls.Call("clear")
		// What shared_preferences_web writes: json.encode of each value, under the legacy store's prefix; another library's item.
		for k, v := range map[string]string{"flutter.fcount": "7", "flutter.fratio": "0.5", "flutter.fname": `"Grace"`,
			"flutter.fflag": "true", "flutter.flist": `["x","y"]`, "theme": "dark"} {
			ls.Call("setItem", k, v)
		}
		flutter, err := p.GetAll(ctx)
		if err != nil {
			o.Fail = err.Error()
			postResult("prefs", o)
			return
		}
		o.Flutter = flutter
		for _, err := range []error{p.SetBool(ctx, "flag", true), p.SetInt(ctx, "count", 42), p.SetDouble(ctx, "ratio", 1.0),
			p.SetString(ctx, "name", "Ada <&>"), p.SetStringList(ctx, "list", []string{"a", "b"}), p.Remove(ctx, "fname")} {
			if err != nil {
				o.Fail = err.Error()
				postResult("prefs", o)
				return
			}
		}
		// The first load's observations go with the second through sessionStorage.
		b, _ := json.Marshal(o.Flutter)
		js.Global().Get("sessionStorage").Call("setItem", "prefstest.flutter", string(b))
		loc := js.Global().Get("location")
		loc.Call("replace", loc.Get("href").String()+"&GLUTTER_PREFS_PHASE=read")
	case "refused":
		js.Global().Get("Function").New(`Object.defineProperty(globalThis, "localStorage", {configurable: true,
			get() { throw new DOMException("The operation is insecure.", "SecurityError"); }});`).Invoke()
		_, _, err := p.GetString(ctx, "k")
		o.Errors["get"] = [2]string{tagOf(err), routeOf(err)}
		err = p.SetString(ctx, "k", "v")
		o.Errors["set"] = [2]string{tagOf(err), routeOf(err)}
	default:
		o.Fail = "no such mode: " + o.Mode
	}
}

func routeOf(err error) string {
	if appErr, ok := errors.FromError(err); ok {
		return appErr.Route()
	}
	return ""
}

func tagOf(err error) string {
	if err == nil {
		return ""
	}
	if appErr, ok := errors.FromError(err); ok {
		return appErr.Tag
	}
	return "untagged"
}

func postResult(kind string, data *observations) {
	if s := js.Global().Get("sessionStorage").Call("getItem", "prefstest.flutter"); s.Type() == js.TypeString {
		_ = json.Unmarshal([]byte(s.String()), &data.Flutter)
	}
	body, err := json.Marshal(map[string]any{"kind": kind, "data": data})
	if err != nil {
		panic(err)
	}
	init := map[string]any{"method": "POST", "headers": map[string]any{"Content-Type": "application/json"}, "body": string(body)}
	js.Global().Call("fetch", web.ResultsPath, init)
}
