// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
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
	// config is the app and SoundCloud's addresses. The client ID and secret travel in the form
	// of every grant, as SoundCloud's guide shows them.
	config *oauth2.Config
}

// PKCE is one sign-in's proof key (RFC 7636) and its state:
//   - the verifier, which only gofi holds until it trades the code. The sign-in link carries its
//     S256 challenge.
//   - the random state the redirect must bring back, which keeps another site from finishing a
//     sign-in gofi did not start.
type PKCE struct {
	// Verifier is the code verifier: 43 characters of base64url, 256 random bits.
	Verifier secrets.Secret
	// State is the random value the redirect must carry back.
	State string
}

// Talking to the token endpoint.
const (
	// maxCode is the longest error code an error repeats.
	maxCode = 64
	// service is what errors call SoundCloud.
	service = "SoundCloud"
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
	return &Client{
		http: httpx.Guard(client),
		config: &oauth2.Config{
			ClientID: id.Reveal(), ClientSecret: secret.Reveal(),
			Endpoint: oauth2.Endpoint{
				AuthURL: endpoints.Authorize, DeviceAuthURL: "", TokenURL: endpoints.Token,
				AuthStyle: oauth2.AuthStyleInParams,
			},
			RedirectURL: redirect, Scopes: nil,
		},
	}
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
	return c.config.AuthCodeURL(pkce.State, oauth2.S256ChallengeOption(pkce.Verifier.Reveal()))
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
//   - error: an error matching [signin.ErrCodeRefused] or [signin.ErrInvalidClient],
//     [ErrRateLimited], [ErrBadResponse], or the call failure.
func (c *Client) Exchange(ctx context.Context, code, verifier secrets.Secret) (oauth.Token, error) {
	token, err := oauth.Call(ctx, c.http, service, func(ctx context.Context) (*oauth2.Token, error) {
		return c.config.Exchange(ctx, code.Reveal(), oauth2.VerifierOption(verifier.Reveal()))
	}, func(err error) error { return tokenFailure(err, errCodeRefused) })
	if err != nil {
		return oauth.Token{}, fmt.Errorf("finish the SoundCloud sign-in: %w", err)
	}

	if token.RefreshToken == "" {
		return oauth.Token{}, fmt.Errorf("finish the SoundCloud sign-in: %w: no refresh token", ErrBadResponse)
	}

	return oauth.TokenOf(token), nil
}

// Refresh spends a refresh token for a new access token and the refresh token that replaces
// it. Only [Session.Access] calls it for a session, so a token is spent in one place.
//
// Parameters:
//   - ctx: bounds the call.
//   - refresh: the refresh token, which SoundCloud no longer accepts once it answers.
//
// Returns:
//   - oauth.Token: the new tokens. Refresh is the token SoundCloud gave in its place, or refresh
//     when SoundCloud gave none.
//   - error: [ErrSignedOut] for an empty refresh token or one SoundCloud no longer accepts, an
//     error matching [signin.ErrInvalidClient], [ErrRateLimited], [ErrBadResponse], or the call
//     failure.
func (c *Client) Refresh(ctx context.Context, refresh secrets.Secret) (oauth.Token, error) {
	return oauth.Renew(ctx, c.http, c.config, service, refresh, ErrSignedOut, tokenFailure)
}

// NewPKCE returns a fresh verifier and a fresh state.
//
// Returns:
//   - PKCE: the proof key and the state.
func NewPKCE() PKCE {
	return PKCE{Verifier: secrets.New(oauth2.GenerateVerifier()), State: rand.Text()}
}
