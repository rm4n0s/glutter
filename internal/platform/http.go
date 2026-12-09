package platform

import (
	"context"
	"io"

	"github.com/rm4n0s/errors"
)

// HTTP is the HTTP client of a platform (step 83.2): the one the images and the SVG pictures of the network are requested with
// when the app gives none. Native platforms use Go's net/http, the web the browser's fetch, so that a web build does not link
// net/http and crypto/tls. Its method may be called from any goroutine but the UI goroutine, and it blocks.
//
// Flutter: no counterpart (dart:io HttpClient, and the browser's on the web)
type HTTP interface {
	// Get requests the URL with the headers. It returns the status, the length of the body (-1 when it is not known) and the
	// body, which the caller closes; a status other than 200 is no error. The error is that of a request that could not be made
	// or answered, and its cause is the error of ctx when ctx ended.
	Get(ctx context.Context, url string, headers map[string]string) (status int, length int64, body io.ReadCloser, err error)
}

// HTTPHost is implemented by the host of the dispatcher (the engine) and found through ui.PlatformDispatcher.HostAs: it gives the
// HTTP client of the platform.
//
// Flutter: no counterpart
type HTTPHost interface {
	// HTTP returns the HTTP client of the platform.
	HTTP() HTTP
}

// UnavailableHTTP is the HTTP of a binding that has no platform with a client, such as a test's: every request fails with
// HTTPUnavailable, as Flutter's tests answer every request with a status of 400.
//
// Flutter: no counterpart (flutter_test's HttpOverrides)
type UnavailableHTTP struct{}

// Get implements HTTP: it fails with HTTPUnavailable.
func (UnavailableHTTP) Get(_ context.Context, url string, _ map[string]string) (int, int64, io.ReadCloser, error) {
	return 0, 0, nil, errors.New(TagHTTPUnavailable, "there is no HTTP client: give one to PaintingBindingOpts.HTTPClient", "url", url)
}

// The tags of the errors an HTTP client returns.
const (
	// TagHTTPUnavailable is the tag of the error of a request made without a client (the metadata "url").
	//
	// Flutter: no counterpart
	TagHTTPUnavailable = "HTTPUnavailable"
	// TagHTTPRequestFailed is the tag of the error of a request that could not be made or answered (the metadata "url"): a URL
	// that is not one, a server that cannot be reached, a body that could not be read, a context that ended (its error is the
	// cause).
	//
	// Flutter: no counterpart
	TagHTTPRequestFailed = "HTTPRequestFailed"
)
