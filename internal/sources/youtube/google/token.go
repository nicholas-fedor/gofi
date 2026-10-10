// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Token is what Google gives for a sign-in: the access token, which lives in memory alone, and
// the refresh token, which the secrets store keeps.
type Token struct {
	// Expires is when the access token stops working.
	Expires time.Time
	// Access is the access token.
	Access secrets.Secret
	// Refresh is the refresh token, or empty for a renewal that gave none.
	Refresh secrets.Secret
}

// Session reads the library of one signed-in account. It renews the access token a minute
// before it expires, and once more when the API refuses it. It is safe for concurrent use.
type Session struct {
	// expires is when access stops working.
	expires time.Time
	// client is the OAuth client.
	client *Client
	// refresh is the refresh token.
	refresh secrets.Secret
	// access is the access token, or empty before the first renewal.
	access secrets.Secret
	// mu guards expires, refresh and access, and lets one renewal run at a time.
	mu sync.Mutex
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

// Token timing.
const (
	// defaultExpiry is how long an access token lasts when Google does not say.
	defaultExpiry = time.Hour
	// renewEarly is how long before its expiry an access token is renewed.
	renewEarly = time.Minute
)

// Refresh trades the refresh token for a new access token.
//
// Parameters:
//   - ctx: bounds the call.
//   - refresh: the refresh token.
//
// Returns:
//   - Token: the new access token, with refresh, or the refresh token Google replaced it with.
//   - error: [ErrSignedOut] for a refresh token Google no longer accepts, [ErrInvalidClient],
//     or the call failure.
func (c *Client) Refresh(ctx context.Context, refresh secrets.Secret) (Token, error) {
	form := url.Values{
		"client_id": {c.id.Reveal()}, "client_secret": {c.secret.Reveal()}, "refresh_token": {refresh.Reveal()},
		"grant_type": {"refresh_token"},
	}

	token, err := c.exchange(ctx, form, ErrSignedOut)
	if err != nil {
		return Token{}, fmt.Errorf("renew the Google sign-in: %w", err)
	}

	if token.Refresh.Empty() {
		token.Refresh = refresh
	}

	return token, nil
}

// Session returns a session that reads the account's library with token.
//
// Parameters:
//   - token: the refresh token, and the access token when one is at hand, such as right after
//     the sign-in.
//
// Returns:
//   - *Session: the session.
func (c *Client) Session(token *Token) *Session {
	return &Session{
		expires: token.Expires, client: c, refresh: token.Refresh, access: token.Access, mu: sync.Mutex{},
	}
}

// exchange sends a form to the token endpoint and reads the tokens it gives.
//
// Parameters:
//   - ctx: bounds the call.
//   - form: the grant, with the client's credentials.
//   - grant: the error invalid_grant becomes.
//
// Returns:
//   - Token: the tokens.
//   - error: as oauthFailure returns, [ErrBadResponse], or the call failure.
func (c *Client) exchange(ctx context.Context, form url.Values, grant error) (Token, error) {
	var answer tokenAnswer

	err := c.postForm(ctx, c.token, form, &answer)
	if err != nil {
		return Token{}, oauthFailure(err, grant)
	}

	if answer.AccessToken == "" {
		return Token{}, fmt.Errorf("%w: no access token", ErrBadResponse)
	}

	expiry := defaultExpiry
	if answer.ExpiresIn > 0 {
		expiry = time.Duration(answer.ExpiresIn) * time.Second
	}

	refresh := secrets.Secret{}
	if answer.RefreshToken != "" {
		refresh = secrets.New(answer.RefreshToken)
	}

	return Token{Expires: time.Now().Add(expiry), Access: secrets.New(answer.AccessToken), Refresh: refresh}, nil
}

// current returns an access token that works: the one held, unless it is about to expire or is
// refused, which a renewal replaces.
//
// Parameters:
//   - ctx: bounds the renewal.
//   - refused: the access token the API refused, or empty. A renewal runs only while the
//     session still holds it, so calls that were refused together renew once.
//
// Returns:
//   - secrets.Secret: the access token.
//   - error: as [Client.Refresh] returns.
func (s *Session) current(ctx context.Context, refused secrets.Secret) (secrets.Secret, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	stale := !refused.Empty() && refused.Reveal() == s.access.Reveal()
	if !s.access.Empty() && !stale && time.Until(s.expires) > renewEarly {
		return s.access, nil
	}

	token, err := s.client.Refresh(ctx, s.refresh)
	if err != nil {
		return secrets.Secret{}, err
	}

	s.access, s.refresh, s.expires = token.Access, token.Refresh, token.Expires

	return s.access, nil
}

// get asks the YouTube Data API for a resource with the session's access token, renewing it
// first when it is about to expire, and once more when the API refuses it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - resource: the resource, such as playlists.
//   - query: the query.
//   - into: what the answer decodes into.
//
// Returns:
//   - error: [ErrSignedOut] when no new access token fixes a refusal, or as getAPI and
//     [Client.Refresh] return.
func (s *Session) get(ctx context.Context, resource string, query url.Values, into any) error {
	access, err := s.current(ctx, secrets.Secret{})
	if err != nil {
		return err
	}

	err = s.client.getAPI(ctx, access, resource, query, into)
	if !errors.Is(err, errUnauthorized) {
		return err
	}

	access, err = s.current(ctx, access)
	if err != nil {
		return err
	}

	err = s.client.getAPI(ctx, access, resource, query, into)
	if errors.Is(err, errUnauthorized) {
		return ErrSignedOut
	}

	return err
}
