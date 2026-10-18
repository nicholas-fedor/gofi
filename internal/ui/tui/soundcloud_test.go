// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/rs/zerolog"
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

// TestSoundCloudSource covers the source the TUI lists for a SoundCloud account: one whose
// source was built lists its playlists through it, reads SoundCloud and names its host, and one
// whose sign-in cannot be read fails every call with the reason and asks to sign in again.
func TestSoundCloudSource(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	fake := soundcloudtest.New(t, nil)
	db := youtubeDB(t)
	creds := secretstest.NewMemory()
	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindSoundCloud, Name: "soundcloud", URL: soundcloud.Home, User: "nick",
		Extra: map[string]string{soundcloud.ExtraRedirect: soundcloud.RedirectURI}, InSearch: true,
	}

	added, err := accounts.Add(ctx, db, creds, &acct, map[string]secrets.Secret{
		soundcloud.FieldClientID:     secrets.New(soundcloudtest.ClientID),
		soundcloud.FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
		soundcloud.FieldRefreshToken: secrets.New(fake.Issue()),
	})
	require.NoError(t, err)

	log := zerolog.Nop()

	list := soundcloudSources(soundcloud.Register(ctx, db, sources.NewRegistry(), creds, fake.Client(), &log))
	require.Len(t, list, 1)

	src := list[0]
	require.NoError(t, src.Err)
	assert.Equal(t, "SoundCloud", src.Name)
	assert.Equal(t, added.Key(), src.Key)
	assert.True(t, src.PlaylistsOnly)
	assert.Equal(t, soundcloudHost, src.Host)
	assert.Equal(t, accounts.StatusUnchecked, src.Status)
	assert.Equal(t, []sources.AlbumSort{sources.SortAdded}, src.Sorts)

	page, err := src.Lists.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 5, page.Total)

	refused := fmt.Errorf("connect soundcloud: %w", sources.ErrSignIn)
	down := soundcloudSource(&soundcloud.Connection{Source: nil, Err: refused, Acct: added})
	assert.Equal(t, accounts.StatusSignIn, down.Status)
	require.ErrorIs(t, down.Err, sources.ErrSignIn)
	assert.Nil(t, down.Art)

	_, err = down.Lists.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 10})
	require.ErrorIs(t, err, sources.ErrSignIn)

	assert.Equal(t, "work", soundcloudName("work"))
}

// TestSoundCloudAdmin covers the adapter handing the SoundCloud dialogs the source the TUI lists
// for a source the manager adds and signs in to again, and handing back the manager's failures.
func TestSoundCloudAdmin(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := youtubeDB(t)
	fake := soundcloudtest.New(t, nil)
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: sources.NewRegistry(), Queue: nil, Creds: secrets.NewHolder(secretstest.NewMemory(), nil, nil),
		HTTP: fake.Client(), DB: db, Settings: settings.New(db, settings.Builtin()), Connector: accounts.NewConnector(nil),
	})
	admin := soundcloudAdmin{soundcloudManager: soundcloud.NewManager(accts, "127.0.0.1:0")}

	link, err := admin.StartSoundCloud(ctx, secrets.New(soundcloudtest.ClientID), secrets.New(soundcloudtest.ClientSecret))
	require.NoError(t, err)
	t.Cleanup(func() { _ = link.Close() })

	require.NoError(t, link.Paste(ctx, designtest.Authorized(t, fake, link)))

	src, err := admin.AddSoundCloud(ctx, link)
	require.NoError(t, err)
	assert.Equal(t, "SoundCloud", src.Name)
	assert.True(t, src.PlaylistsOnly)

	again, err := admin.StartSoundCloudAgain(ctx, src.Key)
	require.NoError(t, err)
	t.Cleanup(func() { _ = again.Close() })

	require.NoError(t, again.Paste(ctx, designtest.Authorized(t, fake, again)))

	relinked, err := admin.RelinkSoundCloud(ctx, src.Key, again)
	require.NoError(t, err)
	assert.Equal(t, src.Key, relinked.Key)
	assert.Equal(t, "SoundCloud", relinked.Name)

	none, err := admin.RelinkSoundCloud(ctx, "soundcloud:99", again)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
	assert.Equal(t, Source{}, none)
}
