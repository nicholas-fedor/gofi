// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Client calls one Jellyfin server as one device.
type Client struct {
	// http sends the requests.
	http *http.Client
	// base is the server URL.
	base *url.URL
	// token is the access token, empty before login.
	token secrets.Secret
	// deviceID identifies this gofi to the server, which ties the token to it.
	deviceID string
}

// Protocol constants.
const (
	// maxResponse bounds an API response body, which is JSON and never audio.
	maxResponse = 64 << 20
	// maxValues bounds the objects and arrays an API response may open, since a body of empty
	// objects would decode each 3 bytes into a whole item. Every listing comes in pages of at most
	// 500 items of a few dozen objects each, far under it.
	maxValues = 256 << 10
	// jsonType is the media type of API requests and responses.
	jsonType = "application/json"
	// headerAccept names the header that lists the media types a response may have.
	headerAccept = "Accept"
	// paramUser names the query parameter that says which user a request is about.
	paramUser = "userId"
)

var (
	// errBadURL is returned by [New] for a server URL that is not http or https.
	errBadURL = errors.New("server URL must start with http:// or https://")
	// errBadCredentials is returned when the server refuses the login or the token, and matches
	// [source.ErrSignIn] and [signin.ErrRefused].
	errBadCredentials = signin.Failure(
		"the server refused the user name, password or token", source.ErrSignIn, signin.ErrRefused,
	)
	// ErrNotFound is returned for an item the server does not have.
	ErrNotFound = cause.New("not found on the server", cause.NotFound)
	// errBadResponse is returned for a response that is not what Jellyfin sends.
	errBadResponse = errors.New("not a Jellyfin server response")
)

// New returns a client for the server at rawURL.
//
// Parameters:
//   - rawURL: the server address, such as https://jellyfin.example.com.
//   - deviceID: a stable ID for this gofi, kept with the source.
//   - token: the access token, or the zero Secret before login.
//   - client: the HTTP client, such as one from [httpx.NewClient]. The client keeps a copy from
//     [httpx.Guard], because requests include the token, a password, or a Quick Connect secret.
//
// Returns:
//   - *Client: the client.
//   - error: a refusal of an address that is not http or https.
func New(rawURL, deviceID string, token secrets.Secret, client *http.Client) (*Client, error) {
	base, err := url.Parse(rawURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, errBadURL
	}

	base.RawQuery, base.Fragment, base.User = "", "", nil
	base.Path = strings.TrimRight(base.Path, "/")

	return &Client{http: httpx.Guard(client), base: base, deviceID: deviceID, token: token}, nil
}

// authorization builds the Authorization header Jellyfin expects from clients.
//
// Returns:
//   - string: the header value, with the token when there is one.
func (c *Client) authorization() string {
	header := fmt.Sprintf(`MediaBrowser Client=%q, Device=%q, DeviceId=%q, Version=%q`,
		build.Name, build.Name, c.deviceID, build.Version())

	if !c.token.Empty() {
		header += fmt.Sprintf(`, Token=%q`, c.token.Reveal())
	}

	return header
}

// change sends one request that changes something on the server, and decodes its JSON answer. The
// server answers HTTP 403 for a change the user may not make, which is no refusal of the
// credentials.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the HTTP method.
//   - path: the API path, such as /Playlists.
//   - query: the query parameters, or nil.
//   - body: a value to send as JSON, or nil.
//   - result: where the answer is decoded, or nil to leave it unread.
//
// Returns:
//   - error: an error matching [source.ErrNotAllowed] for HTTP 403, a refusal of the credentials,
//     [ErrNotFound], a failure for an answer that is not Jellyfin's, or the redacted transport
//     failure.
func (c *Client) change(ctx context.Context, method, path string, query url.Values, body, result any) error {
	resp, err := c.exchange(ctx, method, path, query, body, http.Header{headerAccept: {jsonType}})
	if err != nil {
		return err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%s: %w", path, source.ErrNotAllowed)
	}

	err = statusError(resp.StatusCode)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	if result == nil {
		return nil
	}

	return decodeResponse(resp.Body, path, result)
}

// do sends one request that accepts JSON and returns the response for the caller to read and
// close.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the HTTP method.
//   - path: the API path, such as /System/Info.
//   - query: the query parameters, or nil.
//   - body: a value to send as JSON, or nil.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status.
//   - error: a refusal of the credentials, [ErrNotFound], a failure for an answer that is not
//     Jellyfin's, or the redacted transport failure.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any) (*http.Response, error) {
	return c.send(ctx, method, path, query, body, http.Header{headerAccept: {jsonType}})
}

// exchange sends one request and returns the response for the caller to read and close, whatever
// status it has.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the HTTP method.
//   - path: the API path, such as /System/Info.
//   - query: the query parameters, or nil.
//   - body: a value to send as JSON, or nil.
//   - header: the headers to add, such as Accept with the media types the response may have.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the redacted transport failure.
func (c *Client) exchange(
	ctx context.Context, method, path string, query url.Values, body any, header http.Header,
) (*http.Response, error) {
	target := c.base.JoinPath(path) //nolint:gosec // Each caller escapes the IDs in the path.

	target.RawQuery = query.Encode()

	var reader io.Reader

	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}

		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, httpx.Redact(err))
	}

	maps.Copy(req.Header, header)
	req.Header.Set("Authorization", c.authorization())

	if body != nil {
		req.Header.Set("Content-Type", jsonType)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, httpx.Redact(err))
	}

	return resp, nil
}

// getJSON sends a GET and decodes the JSON response into result.
//
// Parameters:
//   - ctx: bounds the request.
//   - path: the API path.
//   - query: the query parameters, or nil.
//   - result: where the response is decoded.
//
// Returns:
//   - error: the request or decode failure.
func (c *Client) getJSON(ctx context.Context, path string, query url.Values, result any) error {
	resp, err := c.do(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return err
	}

	defer func() { _ = resp.Body.Close() }()

	return decodeResponse(resp.Body, path, result)
}

// send sends one request and returns the response for the caller to read and close.
//
// Parameters:
//   - ctx: bounds the request.
//   - method: the HTTP method.
//   - path: the API path, such as /System/Info.
//   - query: the query parameters, or nil.
//   - body: a value to send as JSON, or nil.
//   - header: the headers to add, such as Accept with the media types the response may have.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status.
//   - error: a refusal of the credentials, [ErrNotFound], a failure for an answer that is not
//     Jellyfin's, or the redacted transport failure.
func (c *Client) send(
	ctx context.Context, method, path string, query url.Values, body any, header http.Header,
) (*http.Response, error) {
	resp, err := c.exchange(ctx, method, path, query, body, header)
	if err != nil {
		return nil, err
	}

	err = statusError(resp.StatusCode)
	if err != nil {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return resp, nil
}

// audioRange returns the headers of a request for part of an item's audio, which may come in any
// media type.
//
// Parameters:
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end.
//
// Returns:
//   - [http.Header]: the Accept and Range headers.
func audioRange(first, last int64) http.Header {
	return http.Header{headerAccept: {anyType}, "Range": {httpx.RangeHeader(first, last)}}
}

// decodeResponse reads a JSON response.
//
// Parameters:
//   - body: the response body.
//   - path: the API path, for errors.
//   - result: where the response is decoded.
//
// Returns:
//   - error: a failure for a body that is not the JSON Jellyfin sends.
func decodeResponse(body io.Reader, path string, result any) error {
	err := json.NewDecoder(httpx.LimitJSON(io.LimitReader(body, maxResponse), maxValues)).Decode(result)
	if err != nil {
		return fmt.Errorf("%s: %w", path, errBadResponse)
	}

	return nil
}

// statusError maps an HTTP status to a package error.
//
// Parameters:
//   - status: the HTTP status code.
//
// Returns:
//   - error: nil for 2xx, a refusal of the credentials, [ErrNotFound], or a failure for an answer
//     that is not Jellyfin's.
func statusError(status int) error {
	switch {
	case status >= http.StatusOK && status < http.StatusMultipleChoices:
		return nil
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return errBadCredentials
	case status == http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("%w: %w", errBadResponse, cause.Status(status))
	}
}
