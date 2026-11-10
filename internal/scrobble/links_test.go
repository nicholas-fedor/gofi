// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestLinks covers linking and unlinking:
//   - the credentials go to the secrets store, one item each, in one write a link.
//   - the link names the account.
//   - the status counts the waiting plays of each service, and of the servers together.
//   - unlinking removes the credentials, the link and the plays, in one write.
func TestLinks(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	creds := secretstest.NewMemory()
	q := queue.New(db)

	linked, err := AnyLinked(ctx, db)
	require.NoError(t, err)
	assert.False(t, linked)

	require.NoError(t, linkListenBrainz(ctx, db, creds, secrets.New(lbToken), lbUser))
	require.NoError(t, linkLastfm(ctx, db, creds, secrets.New("k"), secrets.New("s"), secrets.New("sk"), "fm"))
	require.NoError(t, linkListenBrainz(ctx, db, creds, secrets.New(lbToken), "renamed"))
	assert.Equal(t, 3, creds.Writes(), "each link writes the store once")

	assert.Equal(t, []string{
		itemLastfmKey, itemLastfmSecret, itemLastfmSession, itemListenBrainzToken,
	}, keys(creds.Items()))

	for _, service := range []string{ListenBrainz, ListenBrainz, Lastfm, "subsonic:3", "jellyfin:4"} {
		_, err = q.Add(ctx, &queue.Entry{
			At: time.Now(), Service: service, Artist: "Massive Attack", Title: "Angel", Album: "Mezzanine",
			Ref: "/music/angel.flac", Length: 6*time.Minute + 19*time.Second, ID: 0, Attempts: 0,
		}, time.Now())
		require.NoError(t, err)
	}

	statuses, err := Statuses(ctx, db, builtin)
	require.NoError(t, err)
	assert.Equal(t, []Status{
		{Setting: settings.ListenBrainz, Service: ListenBrainz, User: "renamed", Queued: 2, Linked: true},
		{Setting: settings.Lastfm, Service: Lastfm, User: "fm", Queued: 1, Linked: true},
		{Setting: settings.ScrobbleServers, Service: Servers, User: "", Queued: 2, Linked: false},
	}, statuses)

	require.NoError(t, Unlink(ctx, db, creds, named(t, ListenBrainz)))
	require.NoError(t, Unlink(ctx, db, creds, named(t, Lastfm)))
	assert.Equal(t, 5, creds.Writes(), "each unlink writes the store once")

	statuses, err = Statuses(ctx, db, builtin)
	require.NoError(t, err)
	assert.Equal(t, Status{Setting: settings.ListenBrainz, Service: ListenBrainz, User: "", Queued: 0, Linked: false}, statuses[0])
	assert.Empty(t, creds.Items())

	linked, err = AnyLinked(ctx, db)
	require.NoError(t, err)
	assert.False(t, linked, "nothing is linked")

	_, err = builtin.Named("spotify")
	require.ErrorIs(t, err, ErrUnknownService)
	assert.ErrorContains(t, err, "use listenbrainz or lastfm")
}

// TestLinkFailures covers these failures:
//   - a secrets store that is down, which links nothing and unlinks nothing.
//   - a database that fails to record the link, whose credentials are removed again.
//   - a database that fails to record a link again, which leaves the earlier link's credentials.
func TestLinkFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	creds := secretstest.NewMemory()

	creds.SetDown(true)
	require.ErrorIs(t, linkListenBrainz(ctx, db, creds, secrets.New(lbToken), lbUser), secrets.ErrUnavailable)

	creds.SetDown(false)
	require.NoError(t, linkListenBrainz(ctx, db, creds, secrets.New(lbToken), lbUser))

	creds.SetDown(true)
	require.ErrorIs(t, Unlink(ctx, db, creds, named(t, ListenBrainz)), secrets.ErrUnavailable)

	creds.SetDown(false)

	statuses, err := Statuses(ctx, db, builtin)
	require.NoError(t, err)
	assert.True(t, statuses[0].Linked, "a link whose credentials stay keeps its record")

	require.NoError(t, db.Close())
	require.Error(t, linkLastfm(ctx, db, creds, secrets.New("k"), secrets.New("s"), secrets.New("sk"), "fm"))
	assert.Equal(t, []string{itemListenBrainzToken}, keys(creds.Items()), "the Last.fm credentials are removed again")

	require.Error(t, linkListenBrainz(ctx, db, creds, secrets.New("other-token"), "other"))
	assert.Equal(t, lbToken, creds.Items()[itemListenBrainzToken].Reveal(), "the earlier link keeps its token")

	require.Error(t, Unlink(ctx, db, creds, named(t, ListenBrainz)))

	_, err = Statuses(ctx, db, builtin)
	require.Error(t, err)

	_, err = AnyLinked(ctx, db)
	require.Error(t, err)
}

// keys returns the item names of a secrets store's contents, sorted.
//
// Parameters:
//   - items: the contents.
//
// Returns:
//   - []string: the item names.
func keys(items map[string]secrets.Secret) []string {
	return slices.Sorted(maps.Keys(items))
}

// TestStatusOf covers how a service stands:
//   - linked, with its account from the links.
//   - its queue from the report.
//   - the links' queue before the first report.
//   - the report alone before the links are read.
//   - a service neither knows.
func TestStatusOf(t *testing.T) {
	t.Parallel()

	links := []Status{{Service: ListenBrainz, User: "nick", Queued: 9, Linked: true}}
	reports := []ServiceReport{{Service: ListenBrainz, Queued: 3, Linked: true}, {Service: Lastfm, Queued: 2}}

	assert.Equal(t, Status{Service: ListenBrainz, User: "nick", Queued: 3, Linked: true},
		StatusOf(ListenBrainz, links, reports))
	assert.Equal(t, Status{Service: ListenBrainz, User: "nick", Queued: 9, Linked: true},
		StatusOf(ListenBrainz, links, nil), "the links count the plays before the first report")
	assert.Equal(t, Status{Service: Lastfm, User: "", Queued: 2, Linked: false},
		StatusOf(Lastfm, nil, reports), "the report alone before the links are read")
	assert.Equal(t, Status{Service: Servers, User: "", Queued: 0, Linked: false}, StatusOf(Servers, nil, nil))
}

// TestIsServer covers telling a music server's source key from the sources that hear of no
// plays. Those are the local files, radio, and a YouTube or SoundCloud source. A YouTube or
// SoundCloud key looks like a server's.
func TestIsServer(t *testing.T) {
	t.Parallel()

	assert.True(t, IsServer("subsonic:3"))
	assert.True(t, IsServer("plex:4"))
	assert.False(t, IsServer("youtube:7"))
	assert.False(t, IsServer("soundcloud:8"))
	assert.False(t, IsServer("local"))
	assert.False(t, IsServer("radio"))
}
