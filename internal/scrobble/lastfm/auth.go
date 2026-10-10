// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"fmt"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Session is a signed-in Last.fm account.
type Session struct {
	// Key is the session key, which signs scrobbles for the account and does not expire.
	Key secrets.Secret
	// User is the account's name.
	User string
}

// tokenResult is the answer to auth.getToken.
type tokenResult struct {
	// Token is the request token the user allows.
	Token string `json:"token"`
}

// sessionResult is the answer to auth.getSession.
type sessionResult struct {
	// Session holds the account and its key.
	Session sessionBody `json:"session"`
}

// sessionBody is a signed-in account as auth.getSession sends it.
type sessionBody struct {
	// Name is the account's name.
	Name string `json:"name"`
	// Key is the session key.
	Key string `json:"key"`
}

// Token starts a sign-in: it asks Last.fm for a request token for the user to allow at
// [AuthorizeURL]. A token lasts an hour and serves one sign-in.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - string: the request token.
//   - error: an [*APIError] matching [ErrSignIn] for a refused API key or shared secret, or the
//     call failure.
func (c *Client) Token(ctx context.Context) (string, error) {
	var result tokenResult

	err := c.call(ctx, "auth.getToken", url.Values{}, &result)
	if err != nil {
		return "", err
	}

	if result.Token == "" {
		return "", fmt.Errorf("auth.getToken: %w", ErrBadResponse)
	}

	return result.Token, nil
}

// AuthorizeURL returns the page where the user allows gofi to scrobble with token. The page
// needs the API key to know which application asks, so the link comes as a [secrets.Secret]:
// every way of logging, printing or encoding it shows [secrets.Redacted], and only the prompt
// that shows it to the user reveals it.
//
// Parameters:
//   - token: the request token from [Client.Token].
//
// Returns:
//   - secrets.Secret: the page's address.
func (c *Client) AuthorizeURL(token string) secrets.Secret {
	return secrets.New(AuthURL + "?" + url.Values{"api_key": {c.key.Reveal()}, "token": {token}}.Encode())
}

// Session finishes a sign-in: once the user allowed the request token, Last.fm trades it for a
// session key.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the request token the user allowed.
//
// Returns:
//   - Session: the account and its session key.
//   - error: an [*APIError] matching [ErrNotAllowed] while the user has not allowed the token,
//     or the call failure.
func (c *Client) Session(ctx context.Context, token string) (Session, error) {
	var result sessionResult

	err := c.call(ctx, "auth.getSession", url.Values{"token": {token}}, &result)
	if err != nil {
		return Session{}, err
	}

	if result.Session.Key == "" || result.Session.Name == "" {
		return Session{}, fmt.Errorf("auth.getSession: %w", ErrBadResponse)
	}

	return Session{Key: secrets.New(result.Session.Key), User: result.Session.Name}, nil
}
