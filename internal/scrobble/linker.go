// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Linker links ListenBrainz and Last.fm while gofi runs and unlinks them, as the gofi scrobble
// commands do. Credentials go only to the secrets store the holder holds.
type Linker struct {
	// db is the open store, which holds the links and the queued plays.
	db *store.Store
	// creds holds the secrets store the credentials go to.
	creds *secrets.Holder
	// client sends the requests to ListenBrainz and Last.fm.
	client *http.Client
	// endpoints names the API roots of ListenBrainz and Last.fm.
	endpoints Endpoints
	// services are the scrobbling services, on those roots.
	services Services
	// poll is how often the Last.fm link asks whether the user allowed gofi.
	poll time.Duration
}

// Timing of the wait for a Last.fm sign-in.
const (
	// lastfmPollEvery is how often the wait asks Last.fm whether the user allowed gofi.
	lastfmPollEvery = 2 * time.Second
	// lastfmTokenLife is how long a Last.fm request token lasts, which bounds the wait.
	lastfmTokenLife = time.Hour
)

// NewLinker returns a linker that keeps the links in db and the credentials in the store creds
// holds.
//
// Parameters:
//   - db: the open store.
//   - creds: holds the secrets store.
//   - endpoints: the API roots of ListenBrainz and Last.fm.
//   - client: sends the requests.
//
// Returns:
//   - *Linker: the linker.
func NewLinker(db *store.Store, creds *secrets.Holder, endpoints Endpoints, client *http.Client) *Linker {
	return &Linker{
		db: db, creds: creds, client: client, endpoints: endpoints, services: Builtin(endpoints), poll: lastfmPollEvery,
	}
}

// LinkListenBrainz checks a ListenBrainz user token with ListenBrainz and stores it through
// [LinkListenBrainz], as gofi scrobble listenbrainz login does. Nothing is stored unless
// ListenBrainz takes the token.
//
// Parameters:
//   - ctx: bounds the check and the writes.
//   - token: the user token.
//
// Returns:
//   - string: the token's account.
//   - error: [secrets.ErrNotOpen] or the failure to open the secrets store,
//     [listenbrainz.ErrBadToken], or the call, secrets or database failure.
func (l *Linker) LinkListenBrainz(ctx context.Context, token secrets.Secret) (string, error) {
	creds, err := l.creds.Open(ctx)
	if err != nil {
		return "", err
	}

	client, err := listenbrainz.New(l.endpoints.ListenBrainz, l.client)
	if err != nil {
		return "", fmt.Errorf("listenbrainz: %w", err)
	}

	user, err := client.Validate(ctx, token)
	if err != nil {
		return "", fmt.Errorf("log in to ListenBrainz: %w", err)
	}

	err = LinkListenBrainz(ctx, l.db, creds, token, user)
	if err != nil {
		return "", err
	}

	return user, nil
}

// ScrobbleStatuses reports each scrobbling service through [Statuses], which reads the
// database alone.
//
// Parameters:
//   - ctx: bounds the queries.
//
// Returns:
//   - []Status: each scrobbling service, then the music servers together.
//   - error: the query failure.
func (l *Linker) ScrobbleStatuses(ctx context.Context) ([]Status, error) {
	return Statuses(ctx, l.db, l.services)
}

// StartLastfm starts a Last.fm sign-in with the user's own API account through
// [StartLastfm], as gofi scrobble lastfm login does.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the API key.
//   - secret: the shared secret.
//
// Returns:
//   - *LastfmLink: the sign-in.
//   - error: a refusal matching [lastfm.ErrSignIn], or the call failure.
func (l *Linker) StartLastfm(ctx context.Context, key, secret secrets.Secret) (*LastfmLink, error) {
	return StartLastfm(ctx, l.endpoints.Lastfm, key, secret, l.client)
}

// UnlinkScrobble removes a service's credentials, its link and the plays queued for it, through
// [Unlink].
//
// Parameters:
//   - ctx: bounds the calls.
//   - service: the service's name, such as [ListenBrainz].
//
// Returns:
//   - error: [secrets.ErrNotOpen] or the failure to open the secrets store,
//     [ErrUnknownService], or the secrets or database failure.
func (l *Linker) UnlinkScrobble(ctx context.Context, service string) error {
	unlinked, err := l.services.Named(service)
	if err != nil {
		return err
	}

	creds, err := l.creds.Open(ctx)
	if err != nil {
		return err
	}

	return Unlink(ctx, l.db, creds, unlinked)
}

// WaitLastfm waits for the user to allow gofi on Last.fm for up to an hour, as long as a request
// token lasts. It stores the sign-in once Last.fm hands out its session. The store runs under a
// context that canceling ctx does not stop.
//
// Parameters:
//   - ctx: bounds the wait. The dialog cancels it as it closes.
//   - link: the sign-in.
//
// Returns:
//   - string: the account Last.fm signed in.
//   - error: the cancellation or the end of the wait, [ErrLinkForgotten],
//     [secrets.ErrNotOpen] or the failure to open the secrets store, or the call, secrets or
//     database failure.
func (l *Linker) WaitLastfm(ctx context.Context, link *LastfmLink) (string, error) {
	waitCtx, cancel := context.WithTimeout(ctx, lastfmTokenLife)
	defer cancel()

	signedIn, err := link.Wait(waitCtx, l.poll)
	if err != nil {
		return "", err
	}

	keepCtx, done := accounts.Finishing(ctx)
	defer done()

	creds, err := l.creds.Open(keepCtx)
	if err != nil {
		return "", err
	}

	err = link.Keep(keepCtx, l.db, creds, &signedIn)
	if err != nil {
		return "", err
	}

	return signedIn.User, nil
}
