// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// newSoundCloudAdmin returns an admin with an empty database and the in-memory secrets store,
// whose SoundCloud sign-ins reach a fresh fake SoundCloud and listen on a free port.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accountAdmin: the admin.
//   - *soundcloudtest.Fake: the fake SoundCloud.
//   - *secretstest.Memory: the secrets store.
//   - *sources.Registry: the registry the sources go to.
func newSoundCloudAdmin(t *testing.T) (*accountAdmin, *soundcloudtest.Fake, *secretstest.Memory, *sources.Registry) {
	t.Helper()

	db := youtubeDB(t)
	fake := soundcloudtest.New(t, nil)
	creds := secretstest.NewMemory()
	registry := sources.NewRegistry()

	admin := newAccountAdmin(&adminDeps{
		creds: secrets.NewHolder(creds, nil, nil), registry: registry, connector: testConnector(), http: fake.Client(), queue: nil, db: db,
		cfg: settings.New(db, settings.Builtin()), plexTV: "", soundcloudListen: "127.0.0.1:0",
	})

	return admin, fake, creds, registry
}

// TestAccountAdminAddSoundCloud covers adding a SoundCloud source: the sign-in starts with the
// app typed in, a pasted address approves it, and the add names the source SoundCloud, keeps the
// app and the refresh token in the secrets store, and registers the source, which lists the
// account's playlists. A second add takes the next free name.
func TestAccountAdminAddSoundCloud(t *testing.T) {
	t.Parallel()

	admin, fake, creds, registry := newSoundCloudAdmin(t)
	ctx := t.Context()

	for _, want := range []string{"SoundCloud", "SoundCloud-2"} {
		link, err := admin.StartSoundCloud(ctx, secrets.New(soundcloudtest.ClientID),
			secrets.New(soundcloudtest.ClientSecret))
		require.NoError(t, err)
		t.Cleanup(func() { _ = link.Close() })

		require.NoError(t, link.Paste(ctx, designtest.Authorized(t, fake, link)))

		src, err := admin.AddSoundCloud(ctx, link)
		require.NoError(t, err)
		assert.Equal(t, want, src.Name)
		assert.True(t, src.PlaylistsOnly)
		assert.True(t, holds(t, registry, src.Key))

		page, err := src.Lists.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 10})
		require.NoError(t, err)
		assert.Equal(t, len(soundcloudtest.Playlists())+2, page.Total, "Likes, Reposts and the playlists")
	}

	all, err := accounts.List(ctx, admin.db)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, "nick", all[0].User)

	id, err := creds.Get(ctx, secrets.Item(all[0].ID, soundcloud.FieldClientID))
	require.NoError(t, err)
	assert.Equal(t, soundcloudtest.ClientID, id.Reveal())
}

// TestAccountAdminRelinkSoundCloud covers signing in to a SoundCloud source again with the app it
// keeps: the source keeps its key and its name, and is registered again with the new sign-in.
// Renaming it keeps its key and refuses a name another source has.
func TestAccountAdminRelinkSoundCloud(t *testing.T) {
	t.Parallel()

	admin, fake, creds, registry := newSoundCloudAdmin(t)
	ctx := t.Context()

	acct := accounts.Account{
		Kind: accounts.KindSoundCloud, Name: "soundcloud", URL: soundcloud.Home, User: "nick",
		Extra: map[string]string{soundcloud.ExtraRedirect: "http://127.0.0.1:0/callback"}, InSearch: true,
	}

	added, err := accounts.Add(ctx, admin.db, creds, &acct, map[string]secrets.Secret{
		soundcloud.FieldClientID:     secrets.New(soundcloudtest.ClientID),
		soundcloud.FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
		soundcloud.FieldRefreshToken: secrets.New("spent"),
	})
	require.NoError(t, err)

	key := added.Key()

	link, err := admin.StartSoundCloudAgain(ctx, key)
	require.NoError(t, err)
	t.Cleanup(func() { _ = link.Close() })

	require.NoError(t, link.Paste(ctx, designtest.Authorized(t, fake, link)))

	src, err := admin.RelinkSoundCloud(ctx, key, link)
	require.NoError(t, err)
	assert.Equal(t, key, src.Key)
	assert.Equal(t, "SoundCloud", src.Name)
	assert.True(t, holds(t, registry, key))

	refresh, err := creds.Get(ctx, secrets.Item(added.ID, soundcloud.FieldRefreshToken))
	require.NoError(t, err)
	assert.Equal(t, fake.Refresh(), refresh.Reveal(), "the new sign-in is kept")

	renamed, err := admin.RenameSoundCloud(ctx, key, "work")
	require.NoError(t, err)
	assert.Equal(t, "work", renamed.Name)
	assert.Equal(t, key, renamed.Key())

	_, err = accounts.Add(ctx, admin.db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "youtube", URL: "https://www.youtube.com", InSearch: true,
	}, nil)
	require.NoError(t, err)

	_, err = admin.RenameSoundCloud(ctx, key, "YouTube")
	require.ErrorIs(t, err, accounts.ErrExists)

	_, err = admin.StartSoundCloudAgain(ctx, "soundcloud:99")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
