// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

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

// answerReads sends a call's requests and keeps the first failure to read an answer. x/oauth2
// tells of that failure in its own words alone, without the cause.
type answerReads struct {
	// base sends the requests.
	base http.RoundTripper
	// failure is the first failure to read an answer, or nil.
	failure error
}

// answerBody is an answer's body that tells its reads' failures to the call's [answerReads].
type answerBody struct {
	io.ReadCloser

	// reads keeps the failure.
	reads *answerReads
}

// Talking to the token endpoint.
const (
	// maxCode is the longest error code an error repeats.
	maxCode = 64
	// expiresIn is the token answer's count of seconds the access token lasts.
	expiresIn = "expires_in"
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
//   - error: [ErrCodeRefused], [ErrInvalidClient],
//     [ErrRateLimited], [ErrBadResponse], or the call failure.
func (c *Client) Exchange(ctx context.Context, code, verifier secrets.Secret) (oauth.Token, error) {
	token, err := c.fetch(ctx, ErrCodeRefused, func(ctx context.Context) (*oauth2.Token, error) {
		return c.config.Exchange(ctx, code.Reveal(), oauth2.VerifierOption(verifier.Reveal()))
	})
	if err != nil {
		return oauth.Token{}, fmt.Errorf("finish the SoundCloud sign-in: %w", err)
	}

	if token.RefreshToken == "" {
		return oauth.Token{}, fmt.Errorf("finish the SoundCloud sign-in: %w: no refresh token", ErrBadResponse)
	}

	return tokenOf(token), nil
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
//   - error: [ErrSignedOut] for an empty refresh token or one SoundCloud no longer accepts,
//     [ErrInvalidClient], [ErrRateLimited], [ErrBadResponse], or
//     the call failure.
func (c *Client) Refresh(ctx context.Context, refresh secrets.Secret) (oauth.Token, error) {
	if refresh.Empty() {
		return oauth.Token{}, fmt.Errorf("renew the SoundCloud sign-in: %w: no refresh token", ErrSignedOut)
	}

	spent := &oauth2.Token{
		AccessToken: "", TokenType: "", RefreshToken: refresh.Reveal(), Expiry: time.Time{}, ExpiresIn: 0,
	}

	token, err := c.fetch(ctx, ErrSignedOut, func(ctx context.Context) (*oauth2.Token, error) {
		return c.config.TokenSource(ctx, spent).Token()
	})
	if err != nil {
		return oauth.Token{}, fmt.Errorf("renew the SoundCloud sign-in: %w", err)
	}

	return tokenOf(token), nil
}

// RoundTrip sends the request and hands back its answer with a body that tells its failures.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *[http.Response]: the answer.
//   - error: the request failure.
func (a *answerReads) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := a.base.RoundTrip(req)
	if err != nil {
		return nil, err //nolint:wrapcheck // A RoundTripper hands back its base's failure as it is.
	}

	resp.Body = &answerBody{ReadCloser: resp.Body, reads: a}

	return resp, nil
}

// Read reads the body, and keeps the first failure that is not the body's end.
//
// Parameters:
//   - buf: the buffer to fill.
//
// Returns:
//   - int: the count of bytes read.
//   - error: [io.EOF] at the body's end, or the read's failure, both as they are.
func (b *answerBody) Read(buf []byte) (int, error) {
	n, err := b.ReadCloser.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) && b.reads.failure == nil {
		b.reads.failure = err
	}

	return n, err //nolint:wrapcheck // A body hands back its reads' io.EOF and failures as they are.
}

// fetch makes one call to the token endpoint and reads its failure. The call ends within
// [httpx.APITimeout] and goes through the client's guarded HTTP client.
//
// Parameters:
//   - ctx: bounds the call.
//   - grant: the error SoundCloud's invalid_grant becomes.
//   - call: the call, which sends its requests through the client its context carries.
//
// Returns:
//   - *oauth2.Token: the answer's tokens.
//   - error: the call's end for a call that ran out of time or was canceled, the failure to
//     read the answer, or the answer's failure as [tokenFailure] reads it.
func (c *Client) fetch(
	ctx context.Context, grant error, call func(ctx context.Context) (*oauth2.Token, error),
) (*oauth2.Token, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	reads := &answerReads{base: c.http.Transport, failure: nil}
	if reads.base == nil {
		reads.base = http.DefaultTransport
	}

	client := *c.http

	client.Transport = reads

	token, err := call(context.WithValue(ctx, oauth2.HTTPClient, &client))

	switch {
	case err == nil:
		return token, nil
	case ctx.Err() != nil:
		return nil, fmt.Errorf("reach SoundCloud: %w", context.Cause(ctx))
	case reads.failure != nil:
		return nil, fmt.Errorf("read SoundCloud's answer: %w", httpx.Redact(reads.failure))
	default:
		return nil, tokenFailure(err, grant)
	}
}

// tokenOf returns the tokens of an answer of the token endpoint. The access token lasts the
// seconds of the answer's own expires_in, read as [oauth.NewToken] reads them, so a count too
// long for a [time.Duration] gets an hour. The parsed lifetime would cap such a count at about
// 68 years instead.
//
// Parameters:
//   - token: the answer, as [oauth2.Config] reads it.
//
// Returns:
//   - oauth.Token: the tokens.
func tokenOf(token *oauth2.Token) oauth.Token {
	count := 0

	// A JSON answer's numbers read as float64. One past the range of an int gives no count.
	seconds, ok := token.Extra(expiresIn).(float64)
	if ok && seconds > 0 && seconds < math.MaxInt {
		count = int(seconds)
	}

	return oauth.NewToken(token.AccessToken, token.RefreshToken, count)
}
