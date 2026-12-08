// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"fmt"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// apiSession is a signed-in Last.fm account.
type apiSession struct {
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

// token starts a sign-in: it asks Last.fm for a request token for the user to allow at
// the authorization page. A token lasts an hour and serves one sign-in.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - string: the request token.
//   - error: a Last.fm error matching [ErrSignIn] for a refused API key or shared secret, or the
//     call failure.
func (c *apiClient) token(ctx context.Context) (string, error) {
	var result tokenResult

	err := c.call(ctx, "auth.getToken", url.Values{}, &result)
	if err != nil {
		return "", err
	}

	if result.Token == "" {
		return "", fmt.Errorf("auth.getToken: %w", errBadResponse)
	}

	return result.Token, nil
}

// authorizeURL returns the address of the page where the user allows gofi to scrobble with a
// request token. The address includes the API key, which identifies the application to Last.fm,
// and is a [secrets.Secret] for that reason. Every way of logging, printing or encoding it shows
// [secrets.Redacted]. Only the prompt that shows it to the user reveals it.
//
// Parameters:
//   - token: the request token Last.fm handed out.
//
// Returns:
//   - secrets.Secret: the page's address.
func (c *apiClient) authorizeURL(token string) secrets.Secret {
	return secrets.New(authURL + "?" + url.Values{"api_key": {c.key.Reveal()}, "token": {token}}.Encode())
}

// session finishes a sign-in: once the user allowed the request token, Last.fm trades it for a
// session key.
//
// Parameters:
//   - ctx: bounds the call.
//   - token: the request token the user allowed.
//
// Returns:
//   - apiSession: the account and its session key.
//   - error: a Last.fm error matching [ErrNotAllowed] while the user has not allowed the token,
//     or the call failure.
func (c *apiClient) session(ctx context.Context, token string) (apiSession, error) {
	var result sessionResult

	err := c.call(ctx, "auth.getSession", url.Values{"token": {token}}, &result)
	if err != nil {
		return apiSession{}, err
	}

	if result.Session.Key == "" || result.Session.Name == "" {
		return apiSession{}, fmt.Errorf("auth.getSession: %w", errBadResponse)
	}

	return apiSession{Key: secrets.New(result.Session.Key), User: result.Session.Name}, nil
}
