package netget

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rm4n0s/errors"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			http.NotFound(w, r)
		case "/short":
			// A body shorter than its length: reading it fails.
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("0123456789"))
		default:
			_, _ = w.Write([]byte("hello " + r.Header.Get("X-Name")))
		}
	}))
	t.Cleanup(srv.Close)
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantLength int64
		wantBody   string
	}{
		{"ok, with a header", "/", 200, 11, "hello glutt"},
		{"a status that is not 200 is no error", "/missing", 404, 19, "404 page not found\n"},
	}
	c := New(srv.Client())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, length, body, err := c.Get(context.Background(), srv.URL+tt.path, map[string]string{"X-Name": "glutt"})
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(body)
			if err != nil {
				t.Fatal(err)
			}
			if err := body.Close(); err != nil {
				t.Fatal(err)
			}
			if status != tt.wantStatus || length != tt.wantLength || string(data) != tt.wantBody {
				t.Errorf("Get = %d, %d, %q", status, length, data)
			}
		})
	}
}

func TestGetFailsWithHTTPRequestFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("0123456789"))
	}))
	t.Cleanup(srv.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name      string
		ctx       context.Context
		url       string
		readBody  bool
		route     string
		wantCause error
	}{
		{"a URL that is not one", context.Background(), "http://bad host/\x7f", false, "Client.Get.HTTPRequestFailed", nil},
		{"a server that is not there", context.Background(), closed.URL, false, "Client.Get.HTTPRequestFailed", nil},
		{"a context that ended", canceled, srv.URL, false, "Client.Get.HTTPRequestFailed", context.Canceled},
		{"a body shorter than its length", context.Background(), srv.URL, true, "body.Read.HTTPRequestFailed", io.ErrUnexpectedEOF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, body, err := New(nil).Get(tt.ctx, tt.url, nil)
			if tt.readBody {
				if err != nil {
					t.Fatal(err)
				}
				_, err = io.ReadAll(body)
				_ = body.Close()
			}
			appErr, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("expected *errors.Error, got %T: %v", err, err)
			}
			if !appErr.HasRoute(tt.route) {
				t.Errorf("unexpected failure path: %s", appErr.Route())
			}
			if appErr.Metadata["url"] != tt.url {
				t.Errorf("url = %v", appErr.Metadata["url"])
			}
			if tt.wantCause != nil && !errors.Is(err, tt.wantCause) {
				t.Errorf("error %v is not %v", err, tt.wantCause)
			}
		})
	}
}
