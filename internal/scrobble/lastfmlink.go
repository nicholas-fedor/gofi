// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// LastfmLink is a Last.fm sign-in that waits for the user to allow gofi, as the TUI's Link
// Last.fm dialog runs it. It holds the user's API account and the request token Last.fm handed
// out. The API account stays inside the link until it is stored or the link is forgotten. It is
// safe for concurrent use.
type LastfmLink struct {
	// client calls Last.fm with the API account, or is nil once the link is forgotten.
	client *lastfm.Client
	// key is the API key.
	key secrets.Secret
	// secret is the shared secret.
	secret secrets.Secret
	// token is the request token the user allows.
	token string
	// mu guards the fields above.
	mu sync.Mutex
}

// ErrLinkForgotten is returned for a Last.fm sign-in whose link was forgotten.
var ErrLinkForgotten = errors.New("the Last.fm sign-in was dropped")

// StartLastfm starts a Last.fm sign-in with the user's own API account, as gofi scrobble lastfm
// login does. Last.fm hands out a request token for the user to allow at [LastfmLink.Page].
//
// Parameters:
//   - ctx: bounds the call.
//   - root: the Last.fm API root, such as [Endpoints.Lastfm].
//   - key: the API key.
//   - secret: the shared secret.
//   - client: the HTTP client.
//
// Returns:
//   - *LastfmLink: the sign-in.
//   - error: a refusal matching [lastfm.ErrSignIn], or the call failure.
func StartLastfm(
	ctx context.Context, root string, key, secret secrets.Secret, client *http.Client,
) (*LastfmLink, error) {
	api, err := lastfm.New(root, key, secret, client)
	if err != nil {
		return nil, fmt.Errorf("last.fm: %w", err)
	}

	token, err := api.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("log in to Last.fm: %w", err)
	}

	return &LastfmLink{client: api, key: key, secret: secret, token: token, mu: sync.Mutex{}}, nil
}

// Forget drops the API account and the token.
func (l *LastfmLink) Forget() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.client, l.key, l.secret, l.token = nil, secrets.Secret{}, secrets.Secret{}, ""
}

// Keep stores the sign-in through [LinkLastfm]: the API account and the session's key.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - session: the session [LastfmLink.Wait] returned.
//
// Returns:
//   - error: [ErrLinkForgotten], or the secrets or database failure.
func (l *LastfmLink) Keep(ctx context.Context, db *store.Store, creds secrets.Store, session *lastfm.Session) error {
	l.mu.Lock()

	client, key, secret := l.client, l.key, l.secret
	l.mu.Unlock()

	if client == nil {
		return ErrLinkForgotten
	}

	return LinkLastfm(ctx, db, creds, key, secret, session.Key, session.User)
}

// Page returns the page where the user allows gofi to scrobble. It carries the API key, so it
// comes as a [secrets.Secret] that only what shows it to the user reveals.
//
// Returns:
//   - secrets.Secret: the page's address, or the empty secret once the link is forgotten.
func (l *LastfmLink) Page() secrets.Secret {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.client == nil {
		return secrets.Secret{}
	}

	return l.client.AuthorizeURL(l.token)
}

// Wait asks Last.fm whether the user allowed gofi at once, and then once every poll. It asks
// until Last.fm hands out the session or ctx ends.
//
// Parameters:
//   - ctx: bounds the wait.
//   - poll: the time between two asks.
//
// Returns:
//   - lastfm.Session: the account and its session key.
//   - error: the end of ctx, [ErrLinkForgotten], or a call failure other than the user not
//     having allowed gofi yet.
func (l *LastfmLink) Wait(ctx context.Context, poll time.Duration) (lastfm.Session, error) {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	for {
		l.mu.Lock()

		client, token := l.client, l.token
		l.mu.Unlock()

		if client == nil {
			return lastfm.Session{}, ErrLinkForgotten
		}

		session, err := client.Session(ctx, token)

		switch {
		case err == nil:
			return session, nil
		case !errors.Is(err, lastfm.ErrNotAllowed):
			return lastfm.Session{}, fmt.Errorf("log in to Last.fm: %w", err)
		default:
			// The user has not allowed gofi yet.
		}

		select {
		case <-ctx.Done():
			return lastfm.Session{}, fmt.Errorf("wait for Last.fm: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
