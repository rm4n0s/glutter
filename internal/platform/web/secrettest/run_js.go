//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"log"
	"syscall/js"
	"time"

	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/internal/platform/web"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/securestorage"
)

// observations is what the program posts as the result "secrets".
type observations struct {
	// Errors are the tag and the route of each call's error, by the call.
	Errors map[string][2]string `json:"errors"`
	// Before and After are the numbers of items of localStorage and sessionStorage before and after the calls.
	Before [2]int `json:"before"`
	After  [2]int `json:"after"`
	Fail   string `json:"fail"`
}

func main() {
	contexts := make(chan m.BuildContext, 1)
	go func() {
		o := &observations{Errors: map[string][2]string{}}
		select {
		case bc := <-contexts:
			run(securestorage.Of(bc), o)
		case <-time.After(30 * time.Second):
			o.Fail = "the app did not build"
		}
		postResult(o)
	}()
	app := m.NewBuilder(func(bc m.BuildContext) m.Widget {
		select {
		case contexts <- bc:
		default:
		}
		return m.NewDirectionality(m.TextDirectionLTR, m.NewText("secrets"))
	})
	if err := m.RunApp(app, m.RunAppOpts{AppID: "dev.glutter.secrettest", Window: m.WindowConfig{Title: "Secrets test"}}); err != nil {
		log.Fatal(err)
	}
}

func storageCounts() [2]int {
	return [2]int{js.Global().Get("localStorage").Get("length").Int(), js.Global().Get("sessionStorage").Get("length").Int()}
}

func run(s *securestorage.SecureStorage, o *observations) {
	ctx := context.Background()
	o.Before = storageCounts()
	record := func(call string, err error) {
		o.Errors[call] = [2]string{tagOf(err), routeOf(err)}
	}
	record("Write", s.Write(ctx, "token", "hunter2"))
	_, _, err := s.Read(ctx, "token")
	record("Read", err)
	_, err = s.ContainsKey(ctx, "token")
	record("ContainsKey", err)
	record("Delete", s.Delete(ctx, "token"))
	_, err = s.ReadAll(ctx)
	record("ReadAll", err)
	record("DeleteAll", s.DeleteAll(ctx))
	record("SaveCredential", s.SaveCredential(ctx, securestorage.Credential{Service: "mail", Username: "ada", Password: "pw"}))
	_, _, err = s.ReadCredential(ctx, "mail", "ada")
	record("ReadCredential", err)
	_, err = s.Credentials(ctx, "mail")
	record("Credentials", err)
	record("DeleteCredential", s.DeleteCredential(ctx, "mail", "ada"))
	o.After = storageCounts()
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

func postResult(data *observations) {
	body, err := json.Marshal(map[string]any{"kind": "secrets", "data": data})
	if err != nil {
		panic(err)
	}
	init := map[string]any{"method": "POST", "headers": map[string]any{"Content-Type": "application/json"}, "body": string(body)}
	js.Global().Call("fetch", web.ResultsPath, init)
}
