// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestLinks covers linking and unlinking:
//   - the credentials go to the secrets store, one item each, in one write a link.
//   - the link records the account.
//   - the status counts the waiting plays of each service, and of the servers together.
//   - unlinking removes the credentials, the link, and the plays, in one write.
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

	assert.Equal(t, slices.Concat(named(t, Lastfm).Items(), named(t, ListenBrainz).Items()), keys(creds.Items()))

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
	assert.Equal(t, named(t, ListenBrainz).Items(), keys(creds.Items()), "the Last.fm credentials are removed again")

	require.Error(t, linkListenBrainz(ctx, db, creds, secrets.New("other-token"), "other"))
	assert.Equal(t, lbToken, creds.Items()[named(t, ListenBrainz).Items()[0]].Reveal(),
		"the earlier link keeps its token")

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

// builtin are the services the links tests link, ListenBrainz and Last.fm in that order.
var builtin = newServices(nil)

// named returns one of the services the links tests link.
//
// Parameters:
//   - t: the test.
//   - name: the service's name.
//
// Returns:
//   - Service: the service.
func named(t *testing.T, name string) Service {
	t.Helper()

	service, err := builtin.Named(name)
	require.NoError(t, err)

	return service
}

// openStore opens a database in a fresh directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// linkListenBrainz links the service named as ListenBrainz through [Link] with a token, as a
// sign-in it took.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - token: the token.
//   - user: the token's account.
//
// Returns:
//   - error: the secrets or database failure.
func linkListenBrainz(ctx context.Context, db *store.Store, creds secrets.Store, token secrets.Secret, user string) error {
	service := builtin[0]

	return Link(ctx, db, creds, service, &signin.Result{
		Secrets: map[string]secrets.Secret{service.Items()[0]: token},
		Extra:   nil, Name: "", URL: "", User: user, Software: "", Summary: "", Albums: 0,
	})
}

// linkLastfm links the service named as Last.fm through [Link] with three credentials, as a sign-in
// it took.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - key: the first credential.
//   - secret: the second credential.
//   - session: the third credential.
//   - user: the account.
//
// Returns:
//   - error: the secrets or database failure.
func linkLastfm(
	ctx context.Context, db *store.Store, creds secrets.Store, key, secret, session secrets.Secret, user string,
) error {
	service := builtin[1]
	items := service.Items()

	return Link(ctx, db, creds, service, &signin.Result{
		Secrets: map[string]secrets.Secret{items[0]: key, items[1]: secret, items[2]: session},
		Extra:   nil, Name: "", URL: "", User: user, Software: "", Summary: "", Albums: 0,
	})
}

// TestLinkOf covers how a link stands. It is none before a link, active once linked, and refused
// once the service refused the sign-in. A new link makes it active again and makes the plays that
// waited for the service due at once.
func TestLinkOf(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	creds := secretstest.NewMemory()
	q := queue.New(db)

	state, err := LinkOf(ctx, db, ListenBrainz)
	require.NoError(t, err)
	assert.Equal(t, LinkNone, state)

	require.NoError(t, linkListenBrainz(ctx, db, creds, secrets.New(lbToken), lbUser))

	state, err = LinkOf(ctx, db, ListenBrainz)
	require.NoError(t, err)
	assert.Equal(t, LinkActive, state)

	require.NoError(t, RefuseLink(ctx, db, ListenBrainz))

	state, err = LinkOf(ctx, db, ListenBrainz)
	require.NoError(t, err)
	assert.Equal(t, LinkRefused, state)

	later := time.Now().Add(time.Hour)
	_, err = q.Add(ctx, &queue.Entry{
		At: time.Now(), Service: ListenBrainz, Artist: "Bonobo", Title: "Kiara", Album: "", Ref: "", Length: 0, ID: 0,
		Attempts: 0,
	}, later)
	require.NoError(t, err)

	require.NoError(t, linkListenBrainz(ctx, db, creds, secrets.New(lbToken), lbUser))

	state, err = LinkOf(ctx, db, ListenBrainz)
	require.NoError(t, err)
	assert.Equal(t, LinkActive, state, "a new link clears the refusal")

	due, err := q.Due(ctx, ListenBrainz, time.Now(), named(t, ListenBrainz).Batch())
	require.NoError(t, err)
	assert.Len(t, due, 1, "a new link makes the waiting plays due")

	require.NoError(t, db.Close())

	_, err = LinkOf(ctx, db, ListenBrainz)
	require.Error(t, err)
	require.Error(t, RefuseLink(ctx, db, ListenBrainz))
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
