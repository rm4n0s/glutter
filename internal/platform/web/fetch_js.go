package web

import (
	"bytes"
	"context"
	"io"
	"syscall/js"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/glutter/internal/platform"
)

// Fetch is the HTTP client of a page (step 83.2): the browser's fetch, which keeps net/http and crypto/tls out of the program and
// has the browser's cache, cookies and rules of other origins (a server of another origin answers with
// Access-Control-Allow-Origin, as for Flutter's web images). Get blocks the goroutine that calls it until the whole body is read:
// it is never called on the UI goroutine (SPEC §23.3); NetworkImage and the SVG loaders call it on goroutines of their own.
//
// Flutter: no counterpart (painting/_network_image_web.dart loads with the browser)
type Fetch struct {
	get js.Value
}

var _ platform.HTTP = (*Fetch)(nil)

// NewFetch returns the client.
//
// Flutter: no counterpart
func NewFetch() *Fetch {
	return &Fetch{get: global().Get("Function").New("url", "headers", "signal", "ok", "fail", `
		var reason = function (e) { return e && e.name ? e.name + ": " + (e.message || "") : String(e); };
		try {
			fetch(url, { headers: headers, signal: signal }).then(function (r) {
				return r.arrayBuffer().then(function (b) { ok(r.status, new Uint8Array(b)); });
			}).catch(function (e) { fail(reason(e)); });
		} catch (e) {
			fail(reason(e));
		}`)}
}

// fetched is the answer of one request, or the reason it failed.
type fetched struct {
	status int
	data   []byte
	reason string
	failed bool
}

// Get implements platform.HTTP. The length is that of the body, which is read before Get returns; when ctx ends the request is
// aborted, and the error has the error of ctx as its cause.
//
// Flutter: no counterpart
func (f *Fetch) Get(ctx context.Context, url string, headers map[string]string) (int, int64, io.ReadCloser, error) {
	if ctx.Err() != nil {
		return 0, 0, nil, errors.NewErr(platform.TagHTTPRequestFailed, ctx.Err()).SetMetadata("url", url)
	}
	h := global().Get("Object").New()
	for name, value := range headers {
		h.Set(name, value)
	}
	abort := global().Get("AbortController").New()
	stop := context.AfterFunc(ctx, func() { abort.Call("abort") })
	defer stop()
	done := make(chan fetched, 1)
	var ok, fail js.Func
	// Each callback is made for one request and released when the promise settles: one of the two is called, once.
	release := func() {
		ok.Release()
		fail.Release()
	}
	ok = js.FuncOf(func(_ js.Value, args []js.Value) any {
		data := make([]byte, args[1].Get("length").Int())
		js.CopyBytesToGo(data, args[1])
		done <- fetched{status: args[0].Int(), data: data}
		release()
		return nil
	})
	fail = js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- fetched{reason: args[0].String(), failed: true}
		release()
		return nil
	})
	f.get.Invoke(url, h, abort.Get("signal"), ok, fail)
	r := <-done
	if r.failed {
		if ctx.Err() != nil {
			return 0, 0, nil, errors.NewErr(platform.TagHTTPRequestFailed, ctx.Err()).SetMetadata("url", url, "reason", r.reason)
		}
		return 0, 0, nil, errors.New(platform.TagHTTPRequestFailed, "fetch failed: "+r.reason, "url", url, "reason", r.reason)
	}
	return r.status, int64(len(r.data)), io.NopCloser(bytes.NewReader(r.data)), nil
}
