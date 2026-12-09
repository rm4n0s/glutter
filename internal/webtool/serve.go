package webtool

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// contentTypes are the types of the files of a web build. Everything else is served as
// application/octet-stream.
var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".wasm": "application/wasm",
	".json": "application/json",
	".css":  "text/css; charset=utf-8",
	".png":  "image/png",
	".svg":  "image/svg+xml",
	".ico":  "image/x-icon",
	".txt":  "text/plain; charset=utf-8",
	".ttf":  "font/ttf",
	".otf":  "font/otf",
}

// immutable is the Cache-Control of a file whose name holds the hash of its contents: the browser keeps it for a year
// and never asks the server again (step 83.2).
const immutable = "public, max-age=31536000, immutable"

// Handler serves the directory of a web build (SPEC §23.1): index.html for "/", every file
// with its type (the program as application/wasm, which instantiateStreaming needs), and, to a
// browser that accepts brotli or gzip, the copy of a file compressed by it (file.br, file.gz) in
// place of the file, with Content-Encoding (step 83.2). The pages are cross-origin isolated (the
// COOP and COEP headers), which the audio worklet's shared ring needs (SPEC §28.3). A file whose
// name holds the hash of its contents (IsHashedName: the program, wasm_exec.js, the fonts) is
// kept by the browser for good (Cache-Control: immutable), so that a second visit downloads none
// of them and asks nothing about them; nothing else is cached, so a new build is the one that
// loads. Nothing outside the directory is reachable.
//
// Flutter: no counterpart
func Handler(dir string) http.Handler { return handler(dir, "no-store") }

// CachingHandler is Handler for a build whose other files (index.html) the browser may keep for
// a while too, as a site that is deployed might let it: the measurement of the start with the
// program in the browser's cache (SPEC §15) needs it. A new build is not seen until the time is
// up.
//
// Flutter: no counterpart
func CachingHandler(dir string) http.Handler { return handler(dir, "max-age=600") }

// handler serves dir with the given Cache-Control for the files whose names hold no hash.
func handler(dir, cacheControl string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := path.Clean("/" + r.URL.Path)
		if name == "/" {
			name = "/index.html"
		}
		file := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(name, "/")))
		encoding := ""
		for _, c := range []struct{ coding, ext string }{{"br", ".br"}, {"gzip", ".gz"}} {
			if !accepts(r, c.coding) {
				continue
			}
			if st, err := os.Stat(file + c.ext); err == nil && !st.IsDir() {
				file, encoding = file+c.ext, c.coding
				break
			}
		}
		f, err := os.Open(file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = f.Close() }() // read-only: a failed close loses nothing
		info, err := f.Stat()
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		typ := contentTypes[strings.ToLower(path.Ext(name))]
		if typ == "" {
			typ = "application/octet-stream"
		}
		w.Header().Set("Content-Type", typ)
		if IsHashedName(name) {
			w.Header().Set("Cache-Control", immutable)
		} else {
			w.Header().Set("Cache-Control", cacheControl)
		}
		w.Header().Add("Vary", "Accept-Encoding")
		// Cross-origin isolation: the page may share memory with the audio worklet (a SharedArrayBuffer ring, SPEC §28.3).
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
		if encoding != "" {
			w.Header().Set("Content-Encoding", encoding)
		}
		http.ServeContent(w, r, name, info.ModTime(), f)
	})
}

// accepts says whether the request's Accept-Encoding lists the coding with a quality above 0.
func accepts(r *http.Request, coding string) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), coding) {
			continue
		}
		if q, ok := strings.CutPrefix(strings.ReplaceAll(params, " ", ""), "q="); ok {
			v, err := strconv.ParseFloat(q, 64)
			return err == nil && v > 0
		}
		return true
	}
	return false
}
