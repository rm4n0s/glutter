// Package netget is the HTTP client of the native platforms (step 83.2): GET requests over net/http, with the errors of the module.
// Only the engine's backends of the native platforms and package painting/nethttp import it, so that a web build does not link
// net/http.
package netget

import (
	"context"
	"io"
	"net/http"

	"github.com/rm4n0s/errors"

	"github.com/rm4n0s/glutter/internal/platform"
)

// Client makes GET requests with an http.Client.
//
// Flutter: no counterpart (dart:io HttpClient)
type Client struct {
	client *http.Client
}

var _ platform.HTTP = (*Client)(nil)

// New returns a client that requests with c, or with a new http.Client when c is nil.
//
// Flutter: no counterpart
func New(c *http.Client) *Client {
	if c == nil {
		c = &http.Client{}
	}
	return &Client{client: c}
}

// Get implements platform.HTTP. A body that fails while it is read fails with HTTPRequestFailed too.
//
// Flutter: no counterpart
func (c *Client) Get(ctx context.Context, url string, headers map[string]string) (int, int64, io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, nil, errors.NewErr(platform.TagHTTPRequestFailed, err).SetMetadata("url", url)
	}
	for name, value := range headers {
		req.Header.Add(name, value)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return 0, 0, nil, errors.NewErr(platform.TagHTTPRequestFailed, err).SetMetadata("url", url)
	}
	return resp.StatusCode, resp.ContentLength, &body{rc: resp.Body, url: url}, nil
}

// body is the body of an answer: its errors are the module's.
type body struct {
	rc  io.ReadCloser
	url string
}

func (b *body) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	if err != nil && err != io.EOF {
		return n, errors.NewErr(platform.TagHTTPRequestFailed, err).SetMetadata("url", b.url)
	}
	return n, err
}

func (b *body) Close() error {
	if err := b.rc.Close(); err != nil {
		return errors.NewErr(platform.TagHTTPRequestFailed, err).SetMetadata("url", b.url)
	}
	return nil
}
