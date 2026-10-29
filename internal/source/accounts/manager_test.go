// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// fakeQueue is a live queue that serves a snapshot and records the entries removed from it.
type fakeQueue struct {
	// stateErr fails State when set.
	stateErr error
	// removeErr is what Remove returns for every entry but the ones gone.
	removeErr error
	// gone holds the entries Remove reports as already removed.
	gone map[uint64]bool
	// removed records the entries Remove was asked for, in order.
	removed []uint64
	// state is the snapshot State returns.
	state playback.State
}

// managerFixture holds a manager over a fresh database with two servers, and what it changes.
type managerFixture struct {
	// manager is the manager.
	manager *Manager
	// creds is the secrets store.
	creds *secretstest.Memory
	// queue is the live queue.
	queue *fakeQueue
	// registry lists the sources the manager builds.
	registry *source.Registry
	// db is the database.
	db *store.Store
	// cfg is the settings.
	cfg *settings.Settings
	// navidrome is the key of the Navidrome server.
	navidrome string
	// jellyfin is the key of the Jellyfin server.
	jellyfin string
	// opened records the servers the connector built, as name=token.
	opened []string
}

// errController is a controller that stopped taking commands.
var errController = errors.New("controller stopped")

// The fake stands in for the controller.
var _ QueueEditor = (*fakeQueue)(nil)

// Remove records the entry and returns removeErr, or [playback.ErrNotFound] for an entry gone.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - error: the failure.
func (q *fakeQueue) Remove(_ context.Context, id uint64) error {
	q.removed = append(q.removed, id)

	if q.gone[id] {
		return playback.ErrNotFound
	}

	return q.removeErr
}

// State returns the snapshot, or stateErr.
//
// Returns:
//   - playback.State: the snapshot.
//   - error: stateErr.
func (q *fakeQueue) State(context.Context) (playback.State, error) {
	return q.state, q.stateErr
}

// newManagerFixture opens a database with a Navidrome server and a Jellyfin server, each with a
// token. It builds a manager over the database whose connector builds stub servers. The live
// queue plays a Navidrome song between two others, with another Navidrome song queued.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *managerFixture: the fixture.
func newManagerFixture(t *testing.T) *managerFixture {
	t.Helper()

	ctx := t.Context()
	db := openStore(t)
	creds := secretstest.NewMemory()
	keys := make([]string, 0, 2)

	for _, acct := range []Account{
		{Kind: KindSubsonic, Name: "Navidrome", URL: "https://music.home.lan", User: "nick", Server: "navidrome"},
		{Kind: KindJellyfin, Name: "Jellyfin", URL: "https://jellyfin.home.lan", User: "", Server: ""},
	} {
		added, err := Add(ctx, db, creds, &acct, map[string]secrets.Secret{"token": secrets.New("t")})
		require.NoError(t, err)

		keys = append(keys, added.Key())
	}

	f := &managerFixture{
		creds: creds, registry: source.NewRegistry(), db: db, cfg: settings.New(db, settings.Builtin()),
		navidrome: keys[0], jellyfin: keys[1],
		queue: &fakeQueue{
			stateErr: nil, removeErr: nil, gone: map[uint64]bool{}, removed: nil,
			state: playback.State{
				Queue: []playback.Entry{
					{ID: 1, Item: playback.Item{Source: source.LocalKey}},
					{ID: 2, Item: playback.Item{Source: keys[0]}},
					{ID: 3, Item: playback.Item{Source: keys[1]}},
					{ID: 4, Item: playback.Item{Source: keys[0]}},
				},
				Current: 2,
			},
		},
	}

	opener := stubOpener(t, &f.opened)
	f.manager = NewManager(&ManagerOptions{
		Registry: f.registry, Queue: f.queue, Creds: secrets.NewHolder(creds, nil, nil), HTTP: http.DefaultClient,
		DB: db, Settings: f.cfg, Kinds: map[string]Kind{KindSubsonic: opener, KindJellyfin: opener},
	})

	return f
}

// TestManagerAccounts covers listing the servers by name and finding one by key. It also covers
// a key no server has.
func TestManagerAccounts(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	all, err := f.manager.Accounts(ctx)
	require.NoError(t, err)

	names := make([]string, 0, len(all))
	for i := range all {
		names = append(names, all[i].Key()+" "+all[i].URL)
	}

	assert.Equal(t, []string{f.jellyfin + " https://jellyfin.home.lan", f.navidrome + " https://music.home.lan"}, names)

	acct, err := f.manager.ByKey(ctx, f.navidrome)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome", acct.Name)

	_, err = f.manager.ByKey(ctx, "plex:9")
	require.ErrorIs(t, err, ErrNoAccount)

	assert.Same(t, http.DefaultClient, f.manager.Client())
	assert.Same(t, f.db, f.manager.DB())
}

// TestManagerFreeName covers a name no source has, which stays. It also covers names taken in any
// case, which get the first number from two that no source has.
func TestManagerFreeName(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	for base, want := range map[string]string{"Plex": "Plex", "navidrome": "navidrome-2", "Jellyfin": "Jellyfin-2"} {
		name, err := f.manager.FreeName(ctx, base)
		require.NoError(t, err)
		assert.Equal(t, want, name, base)
	}

	_, err := Add(ctx, f.db, f.creds, &Account{Kind: KindJellyfin, Name: "Jellyfin-2", URL: "https://jf.example"},
		map[string]secrets.Secret{"token": secrets.New("t")})
	require.NoError(t, err)

	name, err := f.manager.FreeName(ctx, "Jellyfin")
	require.NoError(t, err)
	assert.Equal(t, "Jellyfin-3", name)
}

// TestManagerEnlist covers building a server, which the registry lists and plays.
func TestManagerEnlist(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	creds, err := f.manager.OpenSecrets(ctx)
	require.NoError(t, err)

	acct, err := f.manager.ByKey(ctx, f.jellyfin)
	require.NoError(t, err)

	conn := f.manager.Enlist(ctx, creds, &acct)
	require.NoError(t, conn.Err)
	assert.Equal(t, []string{f.jellyfin}, playing(f.registry))
	assert.Equal(t, []string{"Jellyfin=t"}, f.opened)
}

// TestManagerSetInSearch covers putting the music folders and a server in search or leaving
// them out. The registry's listing of the server follows. It also covers a key no server has.
func TestManagerSetInSearch(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()
	enlistAll(t, f)

	require.NoError(t, f.manager.SetInSearch(ctx, source.LocalKey, false))

	on, err := settings.Get(ctx, f.cfg, settings.SearchLocal)
	require.NoError(t, err)
	assert.False(t, on)

	require.NoError(t, f.manager.SetInSearch(ctx, f.jellyfin, true))

	acct, err := Find(ctx, f.db, "Jellyfin")
	require.NoError(t, err)
	assert.True(t, acct.InSearch)
	assert.True(t, listed(t, f.registry, f.jellyfin).InSearch)

	require.NoError(t, f.manager.SetInSearch(ctx, f.jellyfin, false))
	assert.False(t, listed(t, f.registry, f.jellyfin).InSearch, "the registry follows the change")

	require.ErrorIs(t, f.manager.SetInSearch(ctx, "plex:9", true), ErrNoAccount)
}

// TestManagerRemove covers removing a server. Its credentials and record go, and it lists and
// plays no more. Then its songs leave the live queue, the current one last. A song already gone
// is skipped. The other server keeps its credentials, its player and its songs.
func TestManagerRemove(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()
	f.queue.gone[4] = true
	enlistAll(t, f)

	require.NoError(t, f.manager.Remove(ctx, f.navidrome))

	_, err := Find(ctx, f.db, "Navidrome")
	require.ErrorIs(t, err, ErrNoAccount)

	_, err = Find(ctx, f.db, "Jellyfin")
	require.NoError(t, err)
	assert.Len(t, f.creds.Items(), 1, "only the other server's credentials stay")
	assert.Equal(t, []uint64{4, 2}, f.queue.removed)
	assert.False(t, plays(f.registry, f.navidrome), "a removed server plays nothing")
	assert.Equal(t, []string{f.jellyfin}, playing(f.registry))
	assert.Len(t, f.registry.All(), 1, "it lists no more")
}

// enlistAll builds the fixture's servers, as startup does.
//
// Parameters:
//   - t: the test.
//   - f: the fixture.
func enlistAll(t *testing.T, f *managerFixture) {
	t.Helper()

	creds, err := f.manager.OpenSecrets(t.Context())
	require.NoError(t, err)

	for _, key := range []string{f.navidrome, f.jellyfin} {
		acct, findErr := f.manager.ByKey(t.Context(), key)
		require.NoError(t, findErr)
		require.NoError(t, f.manager.Enlist(t.Context(), creds, &acct).Err)
	}
}

// listed returns the source registry lists under key.
//
// Parameters:
//   - t: the test.
//   - registry: the registry.
//   - key: the source's key.
//
// Returns:
//   - source.Connection: the source.
func listed(t *testing.T, registry *source.Registry, key string) source.Connection {
	t.Helper()

	all := registry.All()

	index := slices.IndexFunc(all, func(conn source.Connection) bool { return conn.Key == key })
	require.GreaterOrEqual(t, index, 0, key)

	return all[index]
}

// TestManagerRemoveYouTube covers removing a YouTube source that keeps no credentials while no
// secrets store can open, which it needs none for.
func TestManagerRemoveYouTube(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	f.manager.creds = secrets.NewHolder(nil, nil, nil)

	acct := Account{Kind: KindYouTube, Name: "youtube", URL: "https://www.youtube.com", InSearch: true}
	added, err := Add(t.Context(), f.db, secretstest.NewMemory(), &acct, nil)
	require.NoError(t, err)

	require.NoError(t, f.manager.Remove(t.Context(), added.Key()))

	_, err = Find(t.Context(), f.db, "youtube")
	require.ErrorIs(t, err, ErrNoAccount)
}

// TestManagerRemoveFails covers the removals that fail:
//   - with no secrets store.
//   - for a key no server has.
//   - when the controller cannot be read or refuses a removal.
func TestManagerRemoveFails(t *testing.T) {
	t.Parallel()

	// tests lists each failure with the error it gives.
	tests := []struct {
		// want is the error the removal matches.
		want error
		// setup breaks the fixture.
		setup func(f *managerFixture)
		// name names the case.
		name string
		// key is the removed source, or "" for Navidrome.
		key string
		// kept reports whether the server stays.
		kept bool
	}{
		{
			name: "no secrets store", want: secrets.ErrNotOpen, kept: true,
			setup: func(f *managerFixture) { f.manager.creds = secrets.NewHolder(nil, nil, nil) },
		},
		{name: "unknown", key: "plex:9", want: ErrNoAccount, kept: true, setup: func(*managerFixture) {}},
		{
			name: "secrets down", want: secrets.ErrUnavailable, kept: true,
			setup: func(f *managerFixture) { f.creds.SetDown(true) },
		},
		{
			name: "state", want: errController, kept: false,
			setup: func(f *managerFixture) { f.queue.stateErr = errController },
		},
		{
			name: "remove", want: errController, kept: false,
			setup: func(f *managerFixture) { f.queue.removeErr = errController },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newManagerFixture(t)
			ctx := t.Context()
			tt.setup(f)

			key := tt.key
			if key == "" {
				key = f.navidrome
			}

			require.ErrorIs(t, f.manager.Remove(ctx, key), tt.want)

			_, err := Find(ctx, f.db, "Navidrome")
			assert.Equal(t, tt.kept, err == nil)
		})
	}
}
