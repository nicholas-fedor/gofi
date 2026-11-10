// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Client talks to Google's OAuth endpoints and to the YouTube Data API as one OAuth client.
type Client struct {
	// http sends the requests, and follows no redirect off the server of the first request.
	http *http.Client
	// id is the OAuth client ID.
	id secrets.Secret
	// secret is the OAuth client secret.
	secret secrets.Secret
	// device is the address that starts a device sign-in.
	device string
	// token is the address that gives tokens.
	token string
	// api is the address of the YouTube Data API.
	api string
}

// Google's addresses, and the scope gofi asks for.
const (
	// deviceURL starts a device sign-in.
	deviceURL = "https://oauth2.googleapis.com/device/code"
	// tokenURL trades a device code or a refresh token for an access token.
	tokenURL = "https://oauth2.googleapis.com/token"
	// apiURL is the YouTube Data API v3.
	apiURL = "https://www.googleapis.com/youtube/v3"
	// Scope is the only scope gofi asks for: a read-only view of the account's YouTube.
	Scope = "https://www.googleapis.com/auth/youtube.readonly"
	// bodyLimit is the most of an answer gofi reads.
	bodyLimit = 4 << 20
)

// NewClient returns a client for the user's OAuth client.
//
// Parameters:
//   - client: the HTTP client. The client keeps a copy from [httpx.Guard], because its requests
//     carry the client secret and the tokens.
//   - base: the base URL of a server with Google's paths, such as the end-to-end tests' fake, or
//     "" for Google.
//   - id: the OAuth client ID.
//   - secret: the OAuth client secret.
//
// Returns:
//   - *Client: the client.
func NewClient(client *http.Client, base string, id, secret secrets.Secret) *Client {
	device, token, api := addresses(base)

	return &Client{http: httpx.Guard(client), id: id, secret: secret, device: device, token: token, api: api}
}

// do sends a request and reads up to 4 MiB of its answer.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - int: the HTTP status.
//   - []byte: the body.
//   - error: the request or read failure, with its URL redacted.
func (c *Client) do(req *http.Request) (int, []byte, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("reach Google: %w", httpx.Redact(err))
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, bodyLimit))
	if err != nil {
		return 0, nil, fmt.Errorf("read Google's answer: %w", httpx.Redact(err))
	}

	return resp.StatusCode, body, nil
}

// getAPI asks the YouTube Data API for a resource with an access token and decodes the answer.
//
// Parameters:
//   - ctx: bounds the call.
//   - access: the access token, which travels in the Authorization header alone.
//   - resource: the resource, such as playlists.
//   - query: the query, which carries no credential.
//   - into: what a successful answer decodes into.
//
// Returns:
//   - error: a refusal a new access token fixes, for a token the API refuses, [ErrSignedOut],
//     [youtubekind.ErrAPIDisabled], [youtubekind.ErrQuota], [ErrNotFound], a [*APIError],
//     [ErrBadResponse], or the request failure with its URL redacted.
func (c *Client) getAPI(ctx context.Context, access secrets.Secret, resource string, query url.Values, into any) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+"/"+resource+"?"+query.Encode(), http.NoBody)
	if err != nil {
		return fmt.Errorf("ask the YouTube Data API: %w", httpx.Redact(err))
	}

	req.Header.Set("Authorization", "Bearer "+access.Reveal())
	req.Header.Set("Accept", "application/json")

	status, body, err := c.do(req)
	if err != nil {
		return err
	}

	if status != http.StatusOK {
		return apiAnswer(status, body)
	}

	return decode(body, into)
}

// postForm sends a form to one of Google's OAuth endpoints and decodes the answer.
//
// Parameters:
//   - ctx: bounds the call.
//   - target: the endpoint.
//   - form: the form, which may carry the client secret, a device code or a refresh token.
//   - into: what a successful answer decodes into.
//
// Returns:
//   - error: a [*OAuthError] for an error answer, [ErrBadResponse], or the request failure
//     with its URL redacted.
func (c *Client) postForm(ctx context.Context, target string, form url.Values, into any) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("ask Google: %w", httpx.Redact(err))
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	status, body, err := c.do(req)
	if err != nil {
		return err
	}

	if status != http.StatusOK {
		return oauthAnswer(status, body)
	}

	return decode(body, into)
}

// addresses returns the addresses a client reaches: Google's own, or those of the server at
// base with Google's paths, such as the end-to-end tests' fake.
//
// Parameters:
//   - base: the server's base URL, or "" for Google.
//
// Returns:
//   - device: the address that starts a device sign-in.
//   - token: the address that gives tokens.
//   - api: the address of the YouTube Data API.
//
//nolint:nonamedreturns // Same-type returns need names.
func addresses(base string) (device, token, api string) {
	if base == "" {
		return deviceURL, tokenURL, apiURL
	}

	return base + "/device/code", base + "/token", base + "/youtube/v3"
}

// decode reads a JSON answer.
//
// Parameters:
//   - body: the answer.
//   - into: what it decodes into.
//
// Returns:
//   - error: [ErrBadResponse], which never quotes the answer, since it may hold a token.
func decode(body []byte, into any) error {
	err := json.Unmarshal(body, into)
	if err != nil {
		return fmt.Errorf("%w: %d bytes of JSON that do not decode", ErrBadResponse, len(body))
	}

	return nil
}
