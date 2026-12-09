//go:build js && wasm

package web

import (
	"context"
	"io"
	"syscall/js"
	"testing"
	"time"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/glutter/internal/platform"
)

func TestFetchGet(t *testing.T) {
	// A fetch that records the request and answers 201 with three bytes.
	setGlobal(t, "fetch", js.Global().Get("Function").New("url", "init", `
		globalThis.fetched = { url: url, name: init.headers["X-Name"], hasSignal: !!init.signal };
		return Promise.resolve({ status: 201, arrayBuffer: function () { return Promise.resolve(new Uint8Array([1, 2, 3]).buffer); } });`))
	status, length, body, err := NewFetch().Get(context.Background(), "https://example.invalid/a.png", map[string]string{"X-Name": "glutter"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if status != 201 || length != 3 || string(data) != "\x01\x02\x03" {
		t.Errorf("Get = %d, %d, %v", status, length, data)
	}
	got := js.Global().Get("fetched")
	if got.Get("url").String() != "https://example.invalid/a.png" || got.Get("name").String() != "glutter" || !got.Get("hasSignal").Bool() {
		t.Errorf("request = %s", js.Global().Get("JSON").Call("stringify", got).String())
	}
}

func TestFetchFailsWithHTTPRequestFailed(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name       string
		ctx        context.Context
		fetch      string
		wantReason string
		wantCause  error
	}{
		{"a rejected request", context.Background(), `return Promise.reject(new TypeError("Failed to fetch"));`, "TypeError: Failed to fetch", nil},
		{"a fetch that throws", context.Background(), `throw new TypeError("Invalid header name");`, "TypeError: Invalid header name", nil},
		{"a body that cannot be read", context.Background(),
			`return Promise.resolve({ status: 200, arrayBuffer: function () { return Promise.reject(new Error("aborted")); } });`, "Error: aborted", nil},
		{"a context that ended", canceled, `return new Promise(function () {});`, "", context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setGlobal(t, "fetch", js.Global().Get("Function").New("url", "init", tt.fetch))
			_, _, _, err := NewFetch().Get(tt.ctx, "https://example.invalid/", nil)
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if appErr.Tag != platform.TagHTTPRequestFailed || !appErr.HasRoute("Fetch.Get.HTTPRequestFailed") {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if tt.wantReason != "" && appErr.Metadata["reason"] != tt.wantReason {
				t.Errorf("reason = %v, want %q", appErr.Metadata["reason"], tt.wantReason)
			}
			if tt.wantCause != nil && !errors.Is(err, tt.wantCause) {
				t.Errorf("error %v is not %v", err, tt.wantCause)
			}
		})
	}
}

func TestFetchAbortsWhenTheContextEnds(t *testing.T) {
	// A fetch that settles only when its signal aborts, and marks that it started.
	setGlobal(t, "fetchStarted", false)
	setGlobal(t, "fetch", js.Global().Get("Function").New("url", "init", `
		globalThis.fetchStarted = true;
		return new Promise(function (_, reject) {
			init.signal.addEventListener("abort", function () { reject(new DOMException("The operation was aborted.", "AbortError")); });
		});`))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, _, _, err := NewFetch().Get(ctx, "https://example.invalid/", nil)
		done <- err
	}()
	for !js.Global().Get("fetchStarted").Truthy() {
		time.Sleep(time.Millisecond)
	}
	cancel()
	err := <-done
	appErr, ok := errors.FromError(err)
	if !ok || !errors.Is(err, context.Canceled) || appErr.Metadata["reason"] != "AbortError: The operation was aborted." {
		t.Errorf("error = %v (%v)", err, appErr)
	}
}
