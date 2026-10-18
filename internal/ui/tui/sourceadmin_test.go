// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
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

// errController is a controller that stopped taking commands.
var errController = errors.New("controller stopped")

// The fake stands in for the controller.
var _ queueEditor = (*fakeQueue)(nil)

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

// adminFixture holds an admin over a fresh database with two servers, and what it changes.
type adminFixture struct {
	// admin is the admin.
	admin *accountAdmin
	// creds is the secrets store.
	creds *secretstest.Memory
	// queue is the live queue.
	queue *fakeQueue
	// db is the database.
	db *store.Store
	// cfg is the settings.
	cfg *settings.Settings
	// navidrome is the key of the Navidrome server.
	navidrome string
	// jellyfin is the key of the Jellyfin server.
	jellyfin string
}

// newAdminFixture opens a database with a Navidrome server, which logs in with a password, and
// a Jellyfin server, which logs in with a key, and an admin over it. The live queue plays a
// Navidrome song between two others, with another Navidrome song queued.
func newAdminFixture(t *testing.T) *adminFixture {
	t.Helper()

	ctx := t.Context()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	keys := make([]string, 0, 2)

	for _, acct := range []accounts.Account{
		{Kind: accounts.KindSubsonic, Name: "Navidrome", URL: "https://music.home.lan", User: "nick", Server: "navidrome"},
		{Kind: accounts.KindJellyfin, Name: "Jellyfin", URL: "https://jellyfin.home.lan", User: "", Server: ""},
	} {
		added, addErr := accounts.Add(ctx, db, creds, &acct, map[string]secrets.Secret{"token": secrets.New("t")})
		require.NoError(t, addErr)

		keys = append(keys, added.Key())
	}

	queue := &fakeQueue{
		stateErr: nil, removeErr: nil, gone: map[uint64]bool{}, removed: nil,
		state: playback.State{
			Queue: []playback.Entry{
				{ID: 1, Item: playback.Item{Source: sources.LocalKey}},
				{ID: 2, Item: playback.Item{Source: keys[0]}},
				{ID: 3, Item: playback.Item{Source: keys[1]}},
				{ID: 4, Item: playback.Item{Source: keys[0]}},
			},
			Current: 2,
		},
	}
	cfg := settings.New(db, settings.Builtin())

	return &adminFixture{
		admin: newAccountAdmin(&adminDeps{
			creds: secrets.NewHolder(creds, nil, nil), registry: nil, connector: testConnector(), http: nil, queue: queue, db: db, cfg: cfg, plexTV: "",
		}),
		creds: creds, queue: queue, db: db, cfg: cfg,
		navidrome: keys[0], jellyfin: keys[1],
	}
}

// TestAccountAdminDetails covers the reads for the cards: the servers by name, the secrets
// backend, and the music folders.
func TestAccountAdminDetails(t *testing.T) {
	t.Parallel()

	f := newAdminFixture(t)
	ctx := t.Context()

	_, err := f.cfg.Set(ctx, libraryPathsKey, []string{"/music/a", "/music/b"})
	require.NoError(t, err)

	all, err := f.admin.Accounts(ctx)
	require.NoError(t, err)

	names := make([]string, 0, len(all))
	for i := range all {
		names = append(names, all[i].Key()+" "+all[i].URL)
	}

	assert.Equal(t, []string{f.jellyfin + " https://jellyfin.home.lan", f.navidrome + " https://music.home.lan"}, names)

	backend, err := f.admin.Backend(ctx)
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendKeyring, backend)

	folders, err := f.admin.Folders(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"/music/a", "/music/b"}, folders)
}

// TestAccountAdminSetInSearch covers putting the music folders and a server in search or
// leaving them out, and a key no server has.
func TestAccountAdminSetInSearch(t *testing.T) {
	t.Parallel()

	f := newAdminFixture(t)
	ctx := t.Context()

	require.NoError(t, f.admin.SetInSearch(ctx, sources.LocalKey, false))

	on, err := f.cfg.Bool(ctx, searchLocalKey)
	require.NoError(t, err)
	assert.False(t, on)

	require.NoError(t, f.admin.SetInSearch(ctx, f.jellyfin, true))

	acct, err := accounts.Find(ctx, f.db, "Jellyfin")
	require.NoError(t, err)
	assert.True(t, acct.InSearch)

	require.ErrorIs(t, f.admin.SetInSearch(ctx, "plex:9", true), accounts.ErrNoAccount)
}

// TestAccountAdminRemove covers removing a server: its credentials and record go, then its
// songs leave the live queue, the current one last and a song already gone skipped. The other
// server keeps its credentials and its songs.
func TestAccountAdminRemove(t *testing.T) {
	t.Parallel()

	f := newAdminFixture(t)
	ctx := t.Context()
	f.queue.gone[4] = true

	require.NoError(t, f.admin.Remove(ctx, f.navidrome))

	_, err := accounts.Find(ctx, f.db, "Navidrome")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	_, err = accounts.Find(ctx, f.db, "Jellyfin")
	require.NoError(t, err)
	assert.Len(t, f.creds.Items(), 1, "only the other server's credentials stay")
	assert.Equal(t, []uint64{4, 2}, f.queue.removed)
}

// TestAccountAdminRemoveFails covers the removals that fail: with no secrets store, for a key
// no server has, and when the controller cannot be read or refuses a removal.
func TestAccountAdminRemoveFails(t *testing.T) {
	t.Parallel()

	// tests lists each failure with the error it gives.
	tests := []struct {
		// want is the error the removal matches.
		want error
		// setup breaks the fixture.
		setup func(f *adminFixture)
		// name names the case.
		name string
		// key is the removed source, or "" for Navidrome.
		key string
		// kept reports whether the server stays.
		kept bool
	}{
		{
			name: "no secrets store", want: secrets.ErrNotOpen, kept: true,
			setup: func(f *adminFixture) { f.admin.creds = secrets.NewHolder(nil, nil, nil) },
		},
		{name: "unknown", key: "plex:9", want: accounts.ErrNoAccount, kept: true, setup: func(*adminFixture) {}},
		{
			name: "secrets down", want: secrets.ErrUnavailable, kept: true,
			setup: func(f *adminFixture) { f.creds.SetDown(true) },
		},
		{
			name: "state", want: errController, kept: false,
			setup: func(f *adminFixture) { f.queue.stateErr = errController },
		},
		{
			name: "remove", want: errController, kept: false,
			setup: func(f *adminFixture) { f.queue.removeErr = errController },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newAdminFixture(t)
			ctx := t.Context()
			tt.setup(f)

			key := tt.key
			if key == "" {
				key = f.navidrome
			}

			require.ErrorIs(t, f.admin.Remove(ctx, key), tt.want)

			_, err := accounts.Find(ctx, f.db, "Navidrome")
			assert.Equal(t, tt.kept, err == nil)
		})
	}
}
