// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/oauth"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Session reads the library of one signed-in account. It renews the access token through an
// [oauth.Session], which keeps a refresh token Google replaces. It renews the token a minute
// before it expires, and once more when the API refuses it. It is safe for concurrent use.
type Session struct {
	// client is the OAuth client.
	client *Client
	// tokens keeps the access token working.
	tokens *oauth.Session
}

// tokenAnswer is a token endpoint's answer.
//
//nolint:tagliatelle // The fields match Google's token answer.
type tokenAnswer struct {
	// AccessToken is the access token.
	AccessToken string `json:"access_token"`
	// RefreshToken is the refresh token, which a renewal does not give.
	RefreshToken string `json:"refresh_token"`
	// ExpiresIn is how many seconds the access token lasts.
	ExpiresIn int `json:"expires_in"`
}

// defaultExpiry is how long an access token lasts when Google does not say.
const defaultExpiry = time.Hour

// The OAuth client renews the tokens of its sessions.
var _ oauth.Refresher = (*Client)(nil)

// Refresh trades the refresh token for a new access token.
//
// Parameters:
//   - ctx: bounds the call.
//   - refresh: the refresh token.
//
// Returns:
//   - oauth.Token: the new access token, with refresh, or the refresh token Google replaced it with.
//   - error: [ErrSignedOut] for a refresh token Google no longer accepts, [youtubekind.ErrInvalidClient],
//     or the call failure.
func (c *Client) Refresh(ctx context.Context, refresh secrets.Secret) (oauth.Token, error) {
	form := url.Values{
		"client_id": {c.id.Reveal()}, "client_secret": {c.secret.Reveal()}, "refresh_token": {refresh.Reveal()},
		"grant_type": {"refresh_token"},
	}

	token, err := c.exchange(ctx, form, ErrSignedOut)
	if err != nil {
		return oauth.Token{}, fmt.Errorf("renew the Google sign-in: %w", err)
	}

	if token.Refresh.Empty() {
		token.Refresh = refresh
	}

	return token, nil
}

// Session returns a session that reads the account's library with token.
//
// Parameters:
//   - keeper: keeps a refresh token Google replaces.
//   - token: the refresh token, and the access token when one is at hand, such as right after
//     the sign-in.
//
// Returns:
//   - *Session: the session.
func (c *Client) Session(keeper oauth.Keeper, token *oauth.Token) *Session {
	return &Session{client: c, tokens: oauth.NewSession(c, keeper, token)}
}

// exchange sends a form to the token endpoint and reads the tokens it gives.
//
// Parameters:
//   - ctx: bounds the call.
//   - form: the grant, with the client's credentials.
//   - grant: the error invalid_grant becomes.
//
// Returns:
//   - oauth.Token: the tokens.
//   - error: a sign-in still waiting for approval, a request to check less often,
//     [youtubekind.ErrDenied], [youtubekind.ErrCodeExpired], [youtubekind.ErrInvalidClient],
//     grant, [ErrBadResponse], or the call failure.
func (c *Client) exchange(ctx context.Context, form url.Values, grant error) (oauth.Token, error) {
	var answer tokenAnswer

	err := c.postForm(ctx, c.token, form, &answer)
	if err != nil {
		return oauth.Token{}, oauthFailure(err, grant)
	}

	if answer.AccessToken == "" {
		return oauth.Token{}, fmt.Errorf("%w: no access token", ErrBadResponse)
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

// get asks the YouTube Data API for a resource with the session's access token. It renews the
// token first when it is about to expire, and once more when the API refuses it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - resource: the resource, such as playlists.
//   - query: the query.
//   - into: what the answer decodes into.
//
// Returns:
//   - error: [ErrSignedOut] when no new access token fixes a refusal, the renewal's failure as
//     [Client.Refresh] returns it, [youtubekind.ErrAPIDisabled], [youtubekind.ErrQuota],
//     [ErrNotFound], a [*APIError], [ErrBadResponse], or the request failure with its URL
//     redacted.
func (s *Session) get(ctx context.Context, resource string, query url.Values, into any) error {
	access, err := s.tokens.Access(ctx, secrets.Secret{})
	if err != nil {
		return err //nolint:wrapcheck // The renewal says it renewed the Google sign-in.
	}

	err = s.client.getAPI(ctx, access, resource, query, into)
	if !errors.Is(err, errUnauthorized) {
		return err
	}

	access, err = s.tokens.Access(ctx, access)
	if err != nil {
		return err //nolint:wrapcheck // The renewal says it renewed the Google sign-in.
	}

	err = s.client.getAPI(ctx, access, resource, query, into)
	if errors.Is(err, errUnauthorized) {
		return ErrSignedOut
	}

	return err
}
