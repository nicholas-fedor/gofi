// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/oauth"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
)

// Endpoints are the addresses of SoundCloud's sign-in.
type Endpoints struct {
	// Authorize is the page that asks the user to let the app in, such as
	// https://secure.soundcloud.com/authorize.
	Authorize string
	// Token is the endpoint that gives tokens, such as https://secure.soundcloud.com/oauth/token.
	Token string
}

// Client signs in to SoundCloud as the user's own app, with its client ID, its client secret and
// the redirect address registered with it.
type Client struct {
	// http sends the requests, and follows no redirect off the server of the first request.
	http *http.Client
	// id is the client ID.
	id secrets.Secret
	// secret is the client secret.
	secret secrets.Secret
	// endpoints are the sign-in's addresses.
	endpoints Endpoints
	// redirect is the redirect address registered with the app.
	redirect string
}

// tokenAnswer is the token endpoint's answer.
//
//nolint:tagliatelle // The fields match SoundCloud's token answer.
type tokenAnswer struct {
	// AccessToken is the access token.
	AccessToken string `json:"access_token"`
	// RefreshToken is the refresh token.
	RefreshToken string `json:"refresh_token"`
	// ExpiresIn is how many seconds the access token lasts.
	ExpiresIn int `json:"expires_in"`
}

// Talking to the token endpoint.
const (
	// defaultExpiry is how long an access token lasts when SoundCloud does not say, as its
	// tokens do.
	defaultExpiry = time.Hour
	// bodyLimit is the most of an answer gofi reads.
	bodyLimit = 1 << 20
	// maxCode is the longest error code an error repeats.
	maxCode = 64
)

// The app renews the tokens of its sessions.
var _ oauth.Refresher = (*Client)(nil)

// NewClient returns a client for the user's app.
//
// Parameters:
//   - client: the HTTP client. The client keeps a copy from [httpx.Guard], because its requests
//     carry the client secret, codes and tokens.
//   - endpoints: the sign-in's addresses.
//   - id: the client ID.
//   - secret: the client secret.
//   - redirect: the redirect address registered with the app.
//
// Returns:
//   - *Client: the client.
func NewClient(client *http.Client, endpoints Endpoints, id, secret secrets.Secret, redirect string) *Client {
	return &Client{http: httpx.Guard(client), endpoints: endpoints, redirect: redirect, id: id, secret: secret}
}

// AuthorizeURL returns the sign-in link: the page where the user lets the app in, with the
// client ID, the redirect address, the S256 challenge and the state.
//
// Parameters:
//   - pkce: the sign-in's proof key and state.
//
// Returns:
//   - string: the link.
func (c *Client) AuthorizeURL(pkce PKCE) string {
	query := url.Values{
		"client_id": {c.id.Reveal()}, "redirect_uri": {c.redirect}, "response_type": {"code"},
		"code_challenge": {pkce.Challenge}, "code_challenge_method": {ChallengeMethod}, "state": {pkce.State},
	}

	return c.endpoints.Authorize + "?" + query.Encode()
}

// Exchange trades a sign-in's code for its tokens, with the verifier that proves gofi started
// the sign-in.
//
// Parameters:
//   - ctx: bounds the call.
//   - code: the code the redirect brought.
//   - verifier: the sign-in's code verifier.
//
// Returns:
//   - oauth.Token: the access and refresh tokens.
//   - error: [soundcloudkind.ErrCodeRefused], [soundcloudkind.ErrInvalidClient],
//     [soundcloudkind.ErrRateLimited], [ErrBadResponse], or the call failure.
func (c *Client) Exchange(ctx context.Context, code, verifier secrets.Secret) (oauth.Token, error) {
	form := c.form("authorization_code")
	form.Set("code", code.Reveal())
	form.Set("code_verifier", verifier.Reveal())

	token, err := c.post(ctx, form, soundcloudkind.ErrCodeRefused)
	if err != nil {
		return oauth.Token{}, fmt.Errorf("finish the SoundCloud sign-in: %w", err)
	}

	if token.Refresh.Empty() {
		return oauth.Token{}, fmt.Errorf("finish the SoundCloud sign-in: %w: no refresh token", ErrBadResponse)
	}

	return token, nil
}

// Refresh spends a refresh token for a new access token and the refresh token that replaces
// it. Only [Session.Access] calls it for a session, so a token is spent in one place.
//
// Parameters:
//   - ctx: bounds the call.
//   - refresh: the refresh token, which SoundCloud no longer accepts once it answers.
//
// Returns:
//   - oauth.Token: the new tokens. Refresh is empty only when SoundCloud gave no new one, and the
//     token sent stays the one to keep then.
//   - error: [ErrSignedOut] for a refresh token SoundCloud no longer accepts,
//     [soundcloudkind.ErrInvalidClient], [soundcloudkind.ErrRateLimited], [ErrBadResponse], or
//     the call failure.
func (c *Client) Refresh(ctx context.Context, refresh secrets.Secret) (oauth.Token, error) {
	form := c.form("refresh_token")
	form.Set("refresh_token", refresh.Reveal())

	token, err := c.post(ctx, form, ErrSignedOut)
	if err != nil {
		return oauth.Token{}, fmt.Errorf("renew the SoundCloud sign-in: %w", err)
	}

	return token, nil
}

// form returns a grant's form with the app's credentials and its redirect address, which
// SoundCloud asks for with every grant.
//
// Parameters:
//   - grant: the grant type.
//
// Returns:
//   - [url.Values]: the form.
func (c *Client) form(grant string) url.Values {
	return url.Values{
		"grant_type": {grant}, "client_id": {c.id.Reveal()}, "client_secret": {c.secret.Reveal()},
		"redirect_uri": {c.redirect},
	}
}

// post sends a grant to the token endpoint and reads the tokens it gives.
//
// Parameters:
//   - ctx: bounds the call.
//   - form: the grant.
//   - grant: the error invalid_grant becomes.
//
// Returns:
//   - oauth.Token: the tokens.
//   - error: [soundcloudkind.ErrRateLimited], grant, [soundcloudkind.ErrInvalidClient] or a
//     [*SignInError] for an error answer, [ErrBadResponse], or the call failure with its URL
//     redacted.
func (c *Client) post(ctx context.Context, form url.Values, grant error) (oauth.Token, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoints.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return oauth.Token{}, fmt.Errorf("ask SoundCloud: %w", httpx.Redact(err))
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json; charset=utf-8")

	resp, err := c.http.Do(req)
	if err != nil {
		return oauth.Token{}, fmt.Errorf("reach SoundCloud: %w", httpx.Redact(err))
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, bodyLimit))
	if err != nil {
		return oauth.Token{}, fmt.Errorf("read SoundCloud's answer: %w", httpx.Redact(err))
	}

	if resp.StatusCode != http.StatusOK {
		return oauth.Token{}, tokenFailure(resp.StatusCode, body, grant)
	}

	var answer tokenAnswer

	err = json.Unmarshal(body, &answer)
	if err != nil || answer.AccessToken == "" {
		// The answer may hold a token, so it is never quoted.
		return oauth.Token{}, fmt.Errorf("%w: %d bytes without an access token", ErrBadResponse, len(body))
	}

	expiry := defaultExpiry
	if answer.ExpiresIn > 0 {
		expiry = time.Duration(answer.ExpiresIn) * time.Second
	}

	refresh := secrets.Secret{}
	if answer.RefreshToken != "" {
		refresh = secrets.New(answer.RefreshToken)
	}

	return oauth.Token{Expires: time.Now().Add(expiry), Access: secrets.New(answer.AccessToken), Refresh: refresh}, nil
}
