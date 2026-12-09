package painting

import (
	"context"
	"io"
	"testing"

	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// httpHost is a host of the dispatcher with an HTTP client, as the engine is.
type httpHost struct {
	fakeHost
	client platform.HTTP
}

func (h *httpHost) HTTP() platform.HTTP { return h.client }

// recordingClient answers every request with a status of 204 and records the URL.
type recordingClient struct{ urls []string }

func (c *recordingClient) Get(_ context.Context, url string, _ map[string]string) (int, int64, io.ReadCloser, error) {
	c.urls = append(c.urls, url)
	return 204, 0, io.NopCloser(nil), nil
}

func TestPlatformHTTPClient(t *testing.T) {
	rec := &recordingClient{}
	tests := []struct {
		name string
		host ui.PlatformHost
		want func(HTTPClient) bool
	}{
		{"the host's client", &httpHost{client: rec}, func(c HTTPClient) bool { return c == HTTPClient(rec) }},
		{"a host without one", &httpHost{}, func(c HTTPClient) bool { _, ok := c.(platform.UnavailableHTTP); return ok }},
		{"a host that is not one", &fakeHost{}, func(c HTTPClient) bool { _, ok := c.(platform.UnavailableHTTP); return ok }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := platformHTTPClient(ui.NewPlatformDispatcher(tt.host)); !tt.want(got) {
				t.Errorf("client = %T", got)
			}
		})
	}
}
