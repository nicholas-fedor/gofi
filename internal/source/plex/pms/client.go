// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Identity is how gofi introduces itself in every Plex request.
type Identity struct {
	// ClientID is the stable client identifier for this gofi.
	ClientID string
}

// Protocol constants.
const (
	// maxResponse bounds an API response body, which is JSON and never audio.
	maxResponse = 64 << 20
	// maxValues bounds the objects and arrays an API response may open, since a body of empty
	// objects would decode each 3 bytes into a whole item. Every listing comes in pages of at
	// most 500 items of a few dozen objects each, far under it.
	maxValues = 256 << 10
	// statusTokenExpired is Plex's status for an expired token.
	statusTokenExpired = 498
)

// The schemes of the addresses gofi talks to.
const (
	// SchemeHTTP is plain http, over which a token is sent only to a private network address.
	SchemeHTTP = "http"
	// SchemeHTTPS is https, over which a token is sent anywhere.
	SchemeHTTPS = "https"
)

var (
	// ErrExpired is returned when Plex refuses a token, which a refresh may fix. It matches
	// [source.ErrSignIn], for a token that renewing could not fix.
	ErrExpired = signin.Failure("the Plex token was refused or has expired", source.ErrSignIn)
	// ErrForbidden is returned when Plex refuses the request for this token, such as a server
	// that will not issue transient tokens to it.
	ErrForbidden = cause.New("the Plex server refused the request for this token", cause.Forbidden)
	// ErrNotFound is returned for an item Plex does not have.
	ErrNotFound = cause.New("not found on Plex", cause.NotFound)
	// ErrBadResponse is returned for a response that is not what Plex sends.
	ErrBadResponse = errors.New("not a Plex response")
	// ErrInsecure is returned before a request would send a token over plain http to an
	// address that is not a private, loopback or link-local IP address. It matches
	// [source.ErrSignIn], since a new sign-in finds an address the token may be sent to.
	ErrInsecure = signin.Failure(
		"gofi sends a Plex token only over https, or over http to a private network address", source.ErrSignIn,
	)
)

// headers sets gofi's identity and, when given, the token on a request.
//
// Parameters:
//   - req: the request.
//   - token: the token, or the zero Secret.
func (id Identity) headers(req *http.Request, token secrets.Secret) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Client-Identifier", id.ClientID)
	req.Header.Set("X-Plex-Product", build.Name)
	req.Header.Set("X-Plex-Version", build.Version())
	req.Header.Set("X-Plex-Platform", runtime.GOOS)
	req.Header.Set("X-Plex-Device-Name", build.Name)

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
	ctx context.Context, client *http.Client, id Identity, method string, target *url.URL, token secrets.Secret,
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
//   - req: the request, with gofi's identity and the token in its headers.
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
// JSON. The token goes in a header, so errors that name the path have no credentials in them.
// It goes over https to any address, and over plain http only to a private, loopback or
// link-local IP address.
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
	ctx context.Context, id Identity, method string, target *url.URL, token secrets.Secret,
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

// GetJSON sends a request and decodes its JSON response into result.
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
func GetJSON(
	ctx context.Context, client *http.Client, id Identity, method string, target *url.URL, token secrets.Secret,
	result any,
) error {
	// do closes the body itself when the status is an error.
	resp, err := do(ctx, client, id, method, target, token)
	if err != nil {
		return err
	}

	defer func() { _ = resp.Body.Close() }()

	err = json.NewDecoder(httpx.LimitJSON(io.LimitReader(resp.Body, maxResponse), maxValues)).Decode(result)
	if err != nil {
		return fmt.Errorf("%s: %w", target.Path, ErrBadResponse)
	}

	return nil
}

// secure reports whether a token may be sent to a URL. It may be sent over https anywhere. Over
// plain http it may be sent only to a private, loopback or link-local IP address, as Plex's own
// clients do with Secure connections set to Preferred. A host name over http is refused,
// because it could resolve to any address.
//
// Parameters:
//   - target: the URL.
//
// Returns:
//   - bool: whether the token may be sent to it.
func secure(target *url.URL) bool {
	switch target.Scheme {
	case SchemeHTTPS:
		return true
	case SchemeHTTP:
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
		return fmt.Errorf("%w: %w", ErrBadResponse, cause.Status(status))
	}
}
