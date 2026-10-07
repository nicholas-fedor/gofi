// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"bytes"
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
	// statusTokenExpired is Plex's status for an expired JWT.
	statusTokenExpired = 498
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
)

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
//   - body: a value to send as JSON, or nil.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status.
//   - error: [ErrExpired], [ErrNotFound], [ErrBadResponse], or the redacted transport failure.
func do(
	ctx context.Context, client *http.Client, id identity, method string, target *url.URL, token secrets.Secret,
	body any,
) (*http.Response, error) {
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
		return nil, fmt.Errorf("%s: %w", target.Path, httpx.Redact(err))
	}

	id.headers(req, token)

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", target.Path, httpx.Redact(err))
	}

	err = statusError(resp.StatusCode)
	if err != nil {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%s: %w", target.Path, err)
	}

	return resp, nil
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
//   - body: a value to send as JSON, or nil.
//   - result: where the response is decoded.
//
// Returns:
//   - error: the request or decode failure.
func getJSON(
	ctx context.Context, client *http.Client, id identity, method string, target *url.URL, token secrets.Secret,
	body, result any,
) error {
	resp, err := do(ctx, client, id, method, target, token, body)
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
