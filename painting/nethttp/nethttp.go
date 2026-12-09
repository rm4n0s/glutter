// Package nethttp makes a painting.HTTPClient of an http.Client (step 83.2), for an app that wants its own client: a proxy, a
// timeout, other certificates. The binding's default is the platform's client, which on the web is the browser's fetch; an app
// that uses this package links net/http and crypto/tls, which add about 2 MB to a web build.
package nethttp

import (
	"net/http"

	"github.com/rm4n0s/glutter/internal/netget"
	"github.com/rm4n0s/glutter/internal/platform"
	"github.com/rm4n0s/glutter/painting"
)

// New returns a client that requests with c, or with a new http.Client when c is nil. Give it to
// painting.PaintingBindingOpts.HTTPClient (widgets.RunAppOpts.Painting).
//
// Flutter: no counterpart (painting/_network_image_io.dart debugNetworkImageHttpClientProvider)
func New(c *http.Client) painting.HTTPClient { return netget.New(c) }

// TagHTTPRequestFailed is the tag of the error of a request that could not be made or answered (the metadata "url"): a URL that
// is not one, a server that cannot be reached, a body that could not be read, a context that ended (its error is the cause).
//
// Flutter: no counterpart
const TagHTTPRequestFailed = platform.TagHTTPRequestFailed
