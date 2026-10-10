// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// identity is how gofi introduces itself in every Plex request.
type identity struct {
	// clientID is the stable client identifier for this gofi.
	clientID string
}

// Protocol constants.
const (
	// product names gofi to Plex, as it appears in the user's authorized devices.
	product = "gofi"
	// version is the client version Plex sees.
	version = "0.1.0"
	// maxResponse bounds an API response body, which is JSON and never audio.
	maxResponse = 64 << 20
	// statusTokenExpired is Plex's status for an expired token.
	statusTokenExpired = 498
	// maxRedirects is how many redirects a request follows, as net/http does by default.
	maxRedirects = 10
)

// The schemes of the addresses gofi talks to.
const (
	// schemeHTTP is plain http, which carries a token only to a private network address.
	schemeHTTP = "http"
	// schemeHTTPS is https, which carries a token anywhere.
	schemeHTTPS = "https"
)

var (
	// ErrExpired is returned when Plex refuses a token, which a refresh may fix.
	ErrExpired = errors.New("the Plex token was refused or has expired")
	// ErrForbidden is returned when Plex refuses the request for this token, such as a server
	// that will not issue transient tokens to it.
	ErrForbidden = errors.New("the Plex server refused the request for this token")
	// ErrNotFound is returned for an item Plex does not have.
	ErrNotFound = errors.New("not found on Plex")
	// ErrBadResponse is returned for a response that is not what Plex sends.
	ErrBadResponse = errors.New("not a Plex response")
	// ErrInsecure is returned before a request would carry a token over plain http to an
	// address that is not a private, loopback or link-local IP address.
	ErrInsecure = errors.New("gofi sends a Plex token only over https, or over http to a private network address")
)

// guarded returns a copy of client that follows redirects only on the first request's host and
// never from https to http, because every Plex request carries a token in its headers. Other
// users of client, such as radio streams, keep following redirects anywhere.
//
// Parameters:
//   - client: the HTTP client.
//
// Returns:
//   - *[http.Client]: the copy.
func guarded(client *http.Client) *http.Client {
	copied := *client
	next := client.CheckRedirect

	copied.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		first := via[0].URL

		if req.URL.Host != first.Host || (first.Scheme == schemeHTTPS && req.URL.Scheme != schemeHTTPS) {
			return http.ErrUseLastResponse
		}

		if next != nil {
			return next(req, via)
		}

		if len(via) >= maxRedirects {
			return fmt.Errorf("stopped after %d redirects: %w", maxRedirects, ErrBadResponse)
		}

		return nil
	}

	return &copied
}

// headers sets gofi's identity and, when given, the token on a request.
//
// Parameters:
//   - req: the request.
//   - token: the token, or the zero Secret.
func (id identity) headers(req *http.Request, token secrets.Secret) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Client-Identifier", id.clientID)
	req.Header.Set("X-Plex-Product", product)
	req.Header.Set("X-Plex-Version", version)
	req.Header.Set("X-Plex-Platform", runtime.GOOS)
	req.Header.Set("X-Plex-Device-Name", product)

	if !token.Empty() {
		req.Header.Set("X-Plex-Token", token.Reveal())
	}
}

// do sends one request and returns the response for the caller to read and close.
//
// Parameters:
//   - ctx: bounds the request.
//   - client: the HTTP client.
//   - id: gofi's identity.
//   - method: the HTTP method.
//   - target: the URL, without credentials.
//   - token: the token, or the zero Secret.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status.
//   - error: [ErrExpired], [ErrNotFound], [ErrBadResponse], or the redacted transport failure.
func do(
	ctx context.Context, client *http.Client, id identity, method string, target *url.URL, token secrets.Secret,
) (*http.Response, error) {
	req, err := newRequest(ctx, id, method, target, token)
	if err != nil {
		return nil, err
	}

	return exchange(client, req)
}

// exchange sends a request and checks the response's status.
//
// Parameters:
//   - client: the HTTP client.
//   - req: the request, from [newRequest].
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status, for the caller to read and close.
//   - error: [ErrExpired], [ErrNotFound], [ErrBadResponse], or the redacted transport failure.
func exchange(client *http.Client, req *http.Request) (*http.Response, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", req.URL.Path, httpx.Redact(err))
	}

	err = statusError(resp.StatusCode)
	if err != nil {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%s: %w", req.URL.Path, err)
	}

	return resp, nil
}

// newRequest builds a request with gofi's identity and the token in its headers, asking for
// JSON. The token goes in a header, so errors that name the path carry no credentials, and only
// to an address [secure] allows.
//
// Parameters:
//   - ctx: bounds the request.
//   - id: gofi's identity.
//   - method: the HTTP method.
//   - target: the URL, without credentials.
//   - token: the token, or the zero Secret.
//
// Returns:
//   - *[http.Request]: the request.
//   - error: [ErrInsecure] for a token bound for plain http to a public address, or the
//     redacted failure to build it.
func newRequest(
	ctx context.Context, id identity, method string, target *url.URL, token secrets.Secret,
) (*http.Request, error) {
	if !token.Empty() && !secure(target) {
		return nil, fmt.Errorf("%s://%s: %w", target.Scheme, target.Host, ErrInsecure)
	}

	req, err := http.NewRequestWithContext(ctx, method, target.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", target.Path, httpx.Redact(err))
	}

	id.headers(req, token)

	return req, nil
}

// getJSON sends a request and decodes its JSON response into result.
//
// Parameters:
//   - ctx: bounds the request.
//   - client: the HTTP client.
//   - id: gofi's identity.
//   - method: the HTTP method.
//   - target: the URL.
//   - token: the token, or the zero Secret.
//   - result: where the response is decoded.
//
// Returns:
//   - error: the request or decode failure.
func getJSON(
	ctx context.Context, client *http.Client, id identity, method string, target *url.URL, token secrets.Secret,
	result any,
) error {
	// do closes the body itself when the status is an error.
	resp, err := do(ctx, client, id, method, target, token)
	if err != nil {
		return err
	}

	defer func() { _ = resp.Body.Close() }()

	err = json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(result)
	if err != nil {
		return fmt.Errorf("%s: %w", target.Path, ErrBadResponse)
	}

	return nil
}

// secure reports whether a token may travel to target: over https anywhere, and over plain
// http only to a private, loopback or link-local IP address, as Plex's own clients do with
// Secure connections set to Preferred. A host name over http is refused, because it could
// resolve to any address.
//
// Parameters:
//   - target: the URL.
//
// Returns:
//   - bool: whether the token may travel to it.
func secure(target *url.URL) bool {
	switch target.Scheme {
	case schemeHTTPS:
		return true
	case schemeHTTP:
		return httpx.PrivateIP(target.Hostname())
	default:
		return false
	}
}

// statusError maps an HTTP status to a package error.
//
// Parameters:
//   - status: the HTTP status code.
//
// Returns:
//   - error: nil for 2xx, [ErrExpired], [ErrForbidden], [ErrNotFound], or [ErrBadResponse].
func statusError(status int) error {
	switch {
	case status >= http.StatusOK && status < http.StatusMultipleChoices:
		return nil
	case status == http.StatusUnauthorized || status == statusTokenExpired:
		return ErrExpired
	case status == http.StatusForbidden:
		return ErrForbidden
	case status == http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("%w: HTTP %d", ErrBadResponse, status)
	}
}
