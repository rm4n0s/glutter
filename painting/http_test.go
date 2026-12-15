package painting

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/scheduler"
	"github.com/rm4n0s/glutter/ui"
)

// httpHost is a host of the dispatcher with an HTTP client, as the engine is.
type httpHost struct {
	fakeHost
	client platform.HTTP
	calls  atomic.Int32
}

func (h *httpHost) HTTP() platform.HTTP {
	h.calls.Add(1)
	return h.client
}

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

func TestPaintingBindingLooksUpItsDefaultHTTPClientOnlyOnUse(t *testing.T) {
	hostClient, customClient := &recordingClient{}, &recordingClient{}
	tests := []struct {
		name        string
		custom      HTTPClient
		noScheduler bool
		want        HTTPClient
		wantCalls   int32
	}{
		{name: "default client", want: hostClient, wantCalls: 1},
		{name: "custom client", custom: customClient, want: customClient},
		{name: "no platform", noScheduler: true, want: platform.UnavailableHTTP{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host := &httpHost{client: hostClient}
			var sched *scheduler.SchedulerBinding
			if !tt.noScheduler {
				sched = scheduler.NewSchedulerBinding(ui.NewPlatformDispatcher(host))
			}
			binding := NewPaintingBinding(context.Background(), sched, PaintingBindingOpts{
				Post: func(fn func()) { fn() }, HTTPClient: tt.custom,
			})
			if got := host.calls.Load(); got != 0 {
				t.Errorf("the constructor looked up the platform client %d times", got)
			}
			var callers sync.WaitGroup
			for range 8 {
				callers.Go(func() {
					if got := binding.HTTPClient(); got != tt.want {
						t.Errorf("HTTPClient() = %v (%T), want %v (%T)", got, got, tt.want, tt.want)
					}
				})
			}
			callers.Wait()
			if got := host.calls.Load(); got != tt.wantCalls {
				t.Errorf("the platform client was requested %d times, want %d", got, tt.wantCalls)
			}
		})
	}
}
