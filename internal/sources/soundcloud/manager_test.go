// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// managerFixture holds a manager of the SoundCloud sources and what it reaches.
type managerFixture struct {
	// manager is the manager.
	manager *Manager
	// fake is the fake SoundCloud.
	fake *soundcloudtest.Fake
	// creds is the secrets store.
	creds *secretstest.Memory
	// registry receives the sources.
	registry *sources.Registry
	// db is the database.
	db *store.Store
}

// newManagerFixture returns a manager of the SoundCloud sources over a fresh database and the
// fake SoundCloud, whose sign-ins listen on a free loopback port.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *managerFixture: the fixture.
func newManagerFixture(t *testing.T) *managerFixture {
	t.Helper()

	db := openDB(t)
	fake := soundcloudtest.New(t, nil)
	creds := secretstest.NewMemory()
	registry := sources.NewRegistry()
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: registry, Queue: nil, Creds: secrets.NewHolder(creds, nil, nil), HTTP: fake.Client(),
		DB: db, Settings: settings.New(db, settings.Builtin()), Connector: accounts.NewConnector(nil),
	})

	return &managerFixture{
		manager: NewManager(accts, "127.0.0.1:0", ""), fake: fake, creds: creds, registry: registry, db: db,
	}
}

// holds reports whether registry opens the items of the source with key.
//
// Parameters:
//   - t: the test.
//   - registry: the registry.
//   - key: the source's key.
//
// Returns:
//   - bool: whether a source is registered under key.
func holds(t *testing.T, registry *sources.Registry, key string) bool {
	t.Helper()

	_, err := open.New(registry, nil, nil).Open(t.Context(), &playback.Item{Source: key, Ref: ""})

	return !errors.Is(err, sources.ErrUnknownSource)
}

// TestManagerAddSoundCloud covers adding two sources through the paste of the browser's
// address, named SoundCloud and SoundCloud-2, each registered and listing its playlists, with
// the app kept in the secrets store.
func TestManagerAddSoundCloud(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	for _, want := range []string{"SoundCloud", "SoundCloud-2"} {
		link, err := f.manager.StartSoundCloud(ctx, secrets.New(soundcloudtest.ClientID),
			secrets.New(soundcloudtest.ClientSecret))
		require.NoError(t, err)
		t.Cleanup(func() { _ = link.Close() })

		require.NoError(t, link.Paste(ctx, browse(t, f.fake, link)))

		conn, err := f.manager.AddSoundCloud(ctx, link)
		require.NoError(t, err)
		require.NoError(t, conn.Err)
		assert.Equal(t, want, conn.Acct.Name)
		assert.True(t, holds(t, f.registry, conn.Acct.Key()))

		page, err := conn.Source.Playlists(ctx, media.ListQuery{Offset: 0, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, len(soundcloudtest.Playlists())+2, page.Total, "Likes, Reposts and the playlists")
	}

	all, err := accounts.List(ctx, f.db)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, "nick", all[0].User)

	id, err := f.creds.Get(ctx, secrets.Item(all[0].ID, FieldClientID))
	require.NoError(t, err)
	assert.Equal(t, soundcloudtest.ClientID, id.Reveal())
}

// TestManagerRelinkSoundCloud covers signing in to a source again with the app it keeps, which
// keeps its key and its name and registers it anew with the new sign-in, renaming it, a name
// another source has, and a key no source has.
func TestManagerRelinkSoundCloud(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	acct := accounts.Account{
		Kind: accounts.KindSoundCloud, Name: "soundcloud", URL: Home, User: "nick",
		Extra: map[string]string{ExtraRedirect: "http://127.0.0.1:0/callback"}, InSearch: true,
	}

	added, err := accounts.Add(ctx, f.db, f.creds, &acct, map[string]secrets.Secret{
		FieldClientID:     secrets.New(soundcloudtest.ClientID),
		FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
		FieldRefreshToken: secrets.New("spent"),
	})
	require.NoError(t, err)

	key := added.Key()

	link, err := f.manager.StartSoundCloudAgain(ctx, key)
	require.NoError(t, err)
	t.Cleanup(func() { _ = link.Close() })

	require.NoError(t, link.Paste(ctx, browse(t, f.fake, link)))

	conn, err := f.manager.RelinkSoundCloud(ctx, key, link)
	require.NoError(t, err)
	assert.Equal(t, key, conn.Acct.Key())
	assert.Equal(t, "soundcloud", conn.Acct.Name)
	assert.True(t, holds(t, f.registry, key))

	refresh, err := f.creds.Get(ctx, secrets.Item(added.ID, FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, f.fake.Refresh(), refresh.Reveal(), "the new sign-in is kept")

	renamed, err := f.manager.RenameSoundCloud(ctx, key, "work")
	require.NoError(t, err)
	assert.Equal(t, "work", renamed.Name)
	assert.Equal(t, key, renamed.Key())

	_, err = accounts.Add(ctx, f.db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "youtube", URL: "https://www.youtube.com", InSearch: true,
	}, nil)
	require.NoError(t, err)

	_, err = f.manager.RenameSoundCloud(ctx, key, "YouTube")
	require.ErrorIs(t, err, accounts.ErrExists)

	_, err = f.manager.StartSoundCloudAgain(ctx, "soundcloud:99")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestManagerStartFailsClosed covers the sign-ins that need the secrets store failing before
// they listen when no store can be opened.
func TestManagerStartFailsClosed(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	db := f.db
	closed := NewManager(accounts.NewManager(&accounts.ManagerOptions{
		Registry: f.registry, Queue: nil, Creds: secrets.NewHolder(nil, nil, nil), HTTP: f.fake.Client(),
		DB: db, Settings: settings.New(db, settings.Builtin()), Connector: accounts.NewConnector(nil),
	}), "127.0.0.1:0", "")

	_, err := closed.StartSoundCloud(t.Context(), secrets.New(soundcloudtest.ClientID),
		secrets.New(soundcloudtest.ClientSecret))
	require.ErrorIs(t, err, secrets.ErrNotOpen)

	_, err = closed.StartSoundCloudAgain(t.Context(), "soundcloud:1")
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}
