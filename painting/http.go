package painting

import (
	"context"
	"io"

	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/ui"
)

// HTTPClient makes the GET requests of NetworkImage and of the SVG pictures of the network. Get requests the URL with the
// headers, and returns the status, the length of the body (-1 when it is not known) and the body, which the caller closes; a
// status other than 200 is no error. It is called on a goroutine of its own, never on the UI goroutine, and it may block.
//
// The binding's default is the platform's client: Go's net/http on the native platforms, the browser's fetch on the web (where
// net/http would add megabytes to the program, and the browser's requests have its cookies and its cache). Under a test it fails
// every request with the tag platform.HTTPUnavailable. painting/nethttp makes one of an http.Client.
//
// Flutter: no counterpart (painting/_network_image_io.dart uses dart:io's HttpClient)
type HTTPClient interface {
	Get(ctx context.Context, url string, headers map[string]string) (status int, length int64, body io.ReadCloser, err error)
}

// platformHTTPClient is the client of the host of the dispatcher (the engine's), or one that fails every request.
func platformHTTPClient(d *ui.PlatformDispatcher) HTTPClient {
	var host platform.HTTPHost
	if d != nil && d.HostAs(&host) {
		if c := host.HTTP(); c != nil {
			return c
		}
	}
	return platform.UnavailableHTTP{}
}

// TagHTTPUnavailable is the tag of the error of a request made with the default client of a binding that has no platform
// client, such as a test's (the metadata "url").
//
// Flutter: no counterpart
const TagHTTPUnavailable = platform.TagHTTPUnavailable
