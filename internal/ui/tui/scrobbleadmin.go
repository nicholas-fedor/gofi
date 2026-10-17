// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// ScrobbleLinker links ListenBrainz and Last.fm for the Settings view, and unlinks them, as the
// gofi scrobble commands do. Its calls run outside the update loop. Credentials go only to the
// secrets store, through the scrobble package's own link functions.
type ScrobbleLinker interface {
	// ScrobbleStatuses reports each service's link, account and queued plays.
	ScrobbleStatuses(ctx context.Context) ([]scrobble.Status, error)
	// LinkListenBrainz checks a ListenBrainz user token and stores it.
	LinkListenBrainz(ctx context.Context, token secrets.Secret) (string, error)
	// StartLastfm starts a Last.fm sign-in with the user's own API account.
	StartLastfm(ctx context.Context, key, secret secrets.Secret) (*scrobble.LastfmLink, error)
	// WaitLastfm waits for the user to allow gofi on Last.fm, then stores the sign-in.
	WaitLastfm(ctx context.Context, link *scrobble.LastfmLink) (string, error)
	// UnlinkScrobble removes a service's credentials, its link and its queued plays.
	UnlinkScrobble(ctx context.Context, service string) error
}

// Timing of the wait for a Last.fm sign-in.
const (
	// lastfmPollEvery is how often the wait asks Last.fm whether the user allowed gofi.
	lastfmPollEvery = 2 * time.Second
	// lastfmTokenLife is how long a Last.fm request token lasts, which bounds the wait.
	lastfmTokenLife = time.Hour
)

// The admin links the scrobbling services for the Settings view.
var _ ScrobbleLinker = (*accountAdmin)(nil)

// LinkListenBrainz checks a ListenBrainz user token with ListenBrainz, as gofi scrobble
// listenbrainz login does, and stores it through [scrobble.LinkListenBrainz]. Nothing is
// stored unless ListenBrainz takes the token.
//
// Parameters:
//   - ctx: bounds the check and the writes.
//   - token: the user token.
//
// Returns:
//   - string: the token's account.
//   - error: [secrets.ErrNotOpen] or the failure to open the secrets store, [listenbrainz.ErrBadToken],
//     or the call, secrets or database failure.
func (a *accountAdmin) LinkListenBrainz(ctx context.Context, token secrets.Secret) (string, error) {
	creds, err := a.creds.get(ctx)
	if err != nil {
		return "", err
	}

	client, err := listenbrainz.New(a.scrobble.ListenBrainz, a.http)
	if err != nil {
		return "", fmt.Errorf("listenbrainz: %w", err)
	}

	user, err := client.Validate(ctx, token)
	if err != nil {
		return "", fmt.Errorf("log in to ListenBrainz: %w", err)
	}

	err = scrobble.LinkListenBrainz(ctx, a.db, creds, token, user)
	if err != nil {
		return "", err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return user, nil
}

// ScrobbleStatuses reports each scrobbling service through [scrobble.Statuses], which reads the
// database alone.
//
// Parameters:
//   - ctx: bounds the queries.
//
// Returns:
//   - []scrobble.Status: ListenBrainz, Last.fm, then the music servers together.
//   - error: the query failure.
func (a *accountAdmin) ScrobbleStatuses(ctx context.Context) ([]scrobble.Status, error) {
	return scrobble.Statuses(ctx, a.db) //nolint:wrapcheck // scrobble errors already say what failed.
}

// StartLastfm starts a Last.fm sign-in with the user's own API account through
// [scrobble.StartLastfm], as gofi scrobble lastfm login does.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the API key.
//   - secret: the shared secret.
//
// Returns:
//   - *scrobble.LastfmLink: the sign-in.
//   - error: a refusal matching [lastfm.ErrSignIn], or the call failure.
func (a *accountAdmin) StartLastfm(ctx context.Context, key, secret secrets.Secret) (*scrobble.LastfmLink, error) {
	//nolint:wrapcheck // scrobble errors already say what failed.
	return scrobble.StartLastfm(ctx, a.scrobble.Lastfm, key, secret, a.http)
}

// UnlinkScrobble removes a service's credentials, its link and the plays queued for it, through
// [scrobble.Unlink].
//
// Parameters:
//   - ctx: bounds the calls.
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
//
// Returns:
//   - error: [secrets.ErrNotOpen] or the failure to open the secrets store, [scrobble.ErrUnknownService],
//     or the secrets or database failure.
func (a *accountAdmin) UnlinkScrobble(ctx context.Context, service string) error {
	creds, err := a.creds.get(ctx)
	if err != nil {
		return err
	}

	return scrobble.Unlink(ctx, a.db, creds, service) //nolint:wrapcheck // scrobble errors already say what failed.
}

// WaitLastfm waits for the user to allow gofi on Last.fm, for as long as the request token
// lasts, and stores the sign-in once Last.fm hands out its session. The store runs under a
// context that a cancel no longer stops.
//
// Parameters:
//   - ctx: bounds the wait. The dialog cancels it as it closes.
//   - link: the sign-in.
//
// Returns:
//   - string: the account Last.fm signed in.
//   - error: the cancellation or the end of the wait, [scrobble.ErrLinkForgotten], [secrets.ErrNotOpen]
//     or the failure to open the secrets store, or the call, secrets or database failure.
func (a *accountAdmin) WaitLastfm(ctx context.Context, link *scrobble.LastfmLink) (string, error) {
	waitCtx, cancel := context.WithTimeout(ctx, lastfmTokenLife)
	defer cancel()

	signedIn, err := link.Wait(waitCtx, a.lastfmPoll)
	if err != nil {
		return "", err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	keepCtx, done := accounts.Finishing(ctx)
	defer done()

	creds, err := a.creds.get(keepCtx)
	if err != nil {
		return "", err
	}

	err = link.Keep(keepCtx, a.db, creds, &signedIn)
	if err != nil {
		return "", err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return signedIn.User, nil
}
