// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// scrobbleToken is the ListenBrainz token the admin tests link, distinctive so they can look
// for it.
const scrobbleToken = "tui-lb-token-SECRET-8888"

// scrobbleAdmin returns the admin of a fresh database whose link flows reach a fake ListenBrainz
// and a fake Last.fm, with credentials kept in memory, or no secrets store at all when creds is
// nil.
func scrobbleAdmin(t *testing.T, creds secrets.Store) (*accountAdmin, *lastfmtest.Fake) {
	t.Helper()

	db, cfg := settingsDB(t)
	lb := listenbrainztest.New(t, scrobbleToken, designtest.BoardUser)
	fm := lastfmtest.New(t, designtest.LastfmAccount())

	return newAccountAdmin(&adminDeps{
		creds: creds, open: nil, registry: nil, connector: testConnector(), http: http.DefaultClient, queue: nil, db: db, cfg: cfg,
		keepFile: nil, plexTV: "", scrobble: scrobble.Endpoints{ListenBrainz: lb.URL(), Lastfm: fm.URL()},
		lastfmPoll: 10 * time.Millisecond,
	}), fm
}

// TestScrobbleAdminListenBrainz covers linking ListenBrainz from the Settings view: a token
// ListenBrainz refuses stores nothing, the one it takes is stored in the secrets store and
// names its account in the links, and unlinking removes it again.
func TestScrobbleAdminListenBrainz(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()
	admin, _ := scrobbleAdmin(t, creds)

	_, err := admin.LinkListenBrainz(t.Context(), secrets.New("wrong-token-SECRET"))
	require.ErrorIs(t, err, listenbrainz.ErrBadToken)
	assert.Empty(t, creds.Items())

	user, err := admin.LinkListenBrainz(t.Context(), secrets.New(scrobbleToken))
	require.NoError(t, err)
	assert.Equal(t, designtest.BoardUser, user)
	assert.Len(t, creds.Items(), 1)

	statuses, err := admin.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.Equal(t, scrobble.Status{Service: scrobble.ListenBrainz, User: designtest.BoardUser, Queued: 0, Linked: true},
		statuses[0])

	require.NoError(t, admin.UnlinkScrobble(t.Context(), scrobble.ListenBrainz))
	assert.Empty(t, creds.Items())

	statuses, err = admin.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.False(t, statuses[0].Linked)
}

// TestScrobbleAdminLastfm covers linking Last.fm from the Settings view: the start hands out a
// sign-in, the wait goes on until the user allows gofi, and the sign-in is stored with the API
// account and the session key.
func TestScrobbleAdminLastfm(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()
	admin, fm := scrobbleAdmin(t, creds)

	link, err := admin.StartLastfm(t.Context(), secrets.New(designtest.LastfmAccount().Key), secrets.New(designtest.LastfmAccount().Secret))
	require.NoError(t, err)

	go func() {
		time.Sleep(50 * time.Millisecond)
		fm.Allow()
	}()

	user, err := admin.WaitLastfm(t.Context(), link)
	require.NoError(t, err)
	assert.Equal(t, designtest.BoardUser, user)
	assert.Len(t, creds.Items(), 3, "the API key, the shared secret and the session key")

	statuses, err := admin.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.Equal(t, scrobble.Status{Service: scrobble.Lastfm, User: designtest.BoardUser, Queued: 0, Linked: true}, statuses[1])
}

// TestScrobbleAdminFailures covers the link flows without a secrets store, which store
// nothing, a wait canceled before the user allowed gofi, and a refused API account.
func TestScrobbleAdminFailures(t *testing.T) {
	t.Parallel()

	admin, fm := scrobbleAdmin(t, nil)

	_, err := admin.LinkListenBrainz(t.Context(), secrets.New(scrobbleToken))
	require.ErrorIs(t, err, secrets.ErrNotOpen)
	require.ErrorIs(t, admin.UnlinkScrobble(t.Context(), scrobble.Lastfm), secrets.ErrNotOpen)

	_, err = admin.StartLastfm(t.Context(), secrets.New("wrong-key-SECRET"), secrets.New(designtest.LastfmAccount().Secret))
	require.Error(t, err)

	link, err := admin.StartLastfm(t.Context(), secrets.New(designtest.LastfmAccount().Key), secrets.New(designtest.LastfmAccount().Secret))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = admin.WaitLastfm(ctx, link)
	require.ErrorIs(t, err, context.Canceled)

	fm.AllowAll()

	_, err = admin.WaitLastfm(t.Context(), link)
	require.ErrorIs(t, err, secrets.ErrNotOpen, "Last.fm allowed gofi, but there is nowhere to keep the sign-in")
}
