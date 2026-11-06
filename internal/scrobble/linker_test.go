// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// testLinker returns the linker of a fresh database whose link flows reach a fake ListenBrainz
// and a fake Last.fm. The credentials go to creds. When creds is nil, the linker has no secrets
// store at all.
//
// Parameters:
//   - t: the test.
//   - creds: the secrets store, or nil.
//
// Returns:
//   - *Linker: the linker, which polls Last.fm every 10ms.
//   - *lastfmtest.Fake: the fake Last.fm.
func testLinker(t *testing.T, creds secrets.Store) (*Linker, *lastfmtest.Fake) {
	t.Helper()

	lb := listenbrainztest.New(t, lbToken, lbUser)
	fm := lastfmtest.New(t, fmAccount)

	linker := NewLinker(openStore(t), secrets.NewHolder(creds, nil, nil),
		Endpoints{ListenBrainz: lb.URL(), Lastfm: fm.URL()}, http.DefaultClient)
	linker.poll = 10 * time.Millisecond

	return linker, fm
}

// TestLinkerListenBrainz covers linking ListenBrainz while gofi runs:
//   - a token ListenBrainz refuses stores nothing.
//   - the one it takes is stored in the secrets store and names its account in the links.
//   - unlinking removes it again.
func TestLinkerListenBrainz(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()
	linker, _ := testLinker(t, creds)

	_, err := linker.LinkListenBrainz(t.Context(), secrets.New("wrong-token-SECRET"))
	require.ErrorIs(t, err, listenbrainz.ErrBadToken)
	assert.Empty(t, creds.Items())

	user, err := linker.LinkListenBrainz(t.Context(), secrets.New(lbToken))
	require.NoError(t, err)
	assert.Equal(t, lbUser, user)
	assert.Len(t, creds.Items(), 1)

	statuses, err := linker.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Status{Setting: settings.ListenBrainz, Service: ListenBrainz, User: lbUser, Queued: 0, Linked: true},
		statuses[0])

	require.NoError(t, linker.UnlinkScrobble(t.Context(), ListenBrainz))
	assert.Empty(t, creds.Items())

	statuses, err = linker.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.False(t, statuses[0].Linked)
}

// TestLinkerLastfm covers linking Last.fm while gofi runs:
//   - the start hands out a sign-in.
//   - the wait goes on until the user allows gofi.
//   - the sign-in is stored with the API account and the session key.
func TestLinkerLastfm(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()
	linker, fm := testLinker(t, creds)

	link, err := linker.StartLastfm(t.Context(), secrets.New(fmAccount.Key), secrets.New(fmAccount.Secret))
	require.NoError(t, err)

	go func() {
		time.Sleep(50 * time.Millisecond)
		fm.Allow()
	}()

	user, err := linker.WaitLastfm(t.Context(), link)
	require.NoError(t, err)
	assert.Equal(t, fmAccount.User, user)
	assert.Len(t, creds.Items(), 3, "the API key, the shared secret and the session key")

	statuses, err := linker.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Status{Setting: settings.Lastfm, Service: Lastfm, User: fmAccount.User, Queued: 0, Linked: true}, statuses[1])
}

// TestLinkerFailures covers these failures:
//   - the link flows without a secrets store, which store nothing.
//   - a wait canceled before the user allowed gofi.
//   - a refused API account.
func TestLinkerFailures(t *testing.T) {
	t.Parallel()

	linker, fm := testLinker(t, nil)

	_, err := linker.LinkListenBrainz(t.Context(), secrets.New(lbToken))
	require.ErrorIs(t, err, secrets.ErrNotOpen)
	require.ErrorIs(t, linker.UnlinkScrobble(t.Context(), Lastfm), secrets.ErrNotOpen)

	_, err = linker.StartLastfm(t.Context(), secrets.New("wrong-key-SECRET"), secrets.New(fmAccount.Secret))
	require.Error(t, err)

	link, err := linker.StartLastfm(t.Context(), secrets.New(fmAccount.Key), secrets.New(fmAccount.Secret))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = linker.WaitLastfm(ctx, link)
	require.ErrorIs(t, err, context.Canceled)

	fm.AllowAll()

	_, err = linker.WaitLastfm(t.Context(), link)
	require.ErrorIs(t, err, secrets.ErrNotOpen, "Last.fm allowed gofi, but there is nowhere to keep the sign-in")
}
