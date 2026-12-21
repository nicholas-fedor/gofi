// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"errors"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
)

// Session reads the library of one signed-in account.
//
// It renews the access token through an [oauth.Session], which keeps a refresh token Google
// replaces. It renews the token a minute before it expires, and once more when the API refuses it.
// It is safe for concurrent use.
type Session struct {
	// client is the OAuth client.
	client *Client
	// tokens keeps the access token working.
	tokens *oauth.Session
}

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
//   - error: [ErrSignedOut] for an empty refresh token or one Google no longer accepts,
//     a refusal of the OAuth client, a failure for an answer gofi cannot read, or the call failure.
func (c *Client) Refresh(ctx context.Context, refresh secrets.Secret) (oauth.Token, error) {
	return oauth.Renew(ctx, c.http, c.config, service, refresh, ErrSignedOut, oauthFailure)
}

// Session returns a session that reads the account's library with token.
//
// Parameters:
//   - keeper: keeps a refresh token Google replaces.
//   - token: the refresh token, and the access token when one is at hand, such as right after the
//     sign-in.
//
// Returns:
//   - *Session: the session.
func (c *Client) Session(keeper oauth.Keeper, token *oauth.Token) *Session {
	return &Session{client: c, tokens: oauth.NewSession(c, keeper, token)}
}

// get asks the YouTube Data API for a resource with the session's access token. It renews the token
// first when it is about to expire, and once more when the API refuses it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - resource: the resource, such as playlists.
//   - query: the query.
//   - into: what the answer decodes into.
//
// Returns:
//   - error: [ErrSignedOut] when no new access token fixes a refusal, the renewal's failure as
//     [Client.Refresh] returns it, errors matching [signin.ErrAPIDisabled] or [signin.ErrQuota], an
//     error for a playlist the API does not have, an error with the API's reason and message for
//     any other refusal, an error for an answer gofi cannot read, or the request failure with its
//     URL redacted.
func (s *Session) get(ctx context.Context, resource string, query url.Values, into any) error {
	access, err := s.tokens.Access(ctx, secrets.Secret{})
	if err != nil {
		return err
	}

	err = s.client.getAPI(ctx, access, resource, query, into)
	if !errors.Is(err, errUnauthorized) {
		return err
	}

	access, err = s.tokens.Access(ctx, access)
	if err != nil {
		return err
	}

	err = s.client.getAPI(ctx, access, resource, query, into)
	if errors.Is(err, errUnauthorized) {
		return ErrSignedOut
	}

	return err
}
