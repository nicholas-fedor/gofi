// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// TestRegisterSoundCloud covers a SoundCloud account inside the running gofi: with its sign-in
// in the secrets store, it registers and lists its playlists alone, named SoundCloud, and
// without a store it is listed asking to sign in again and registers nothing.
func TestRegisterSoundCloud(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	fake := soundcloudtest.New(t, nil)

	sess, err := session.Open(ctx, t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	creds := secretstest.NewMemory()
	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindSoundCloud, Name: "soundcloud", URL: soundcloud.Home, User: "nick",
		Extra: map[string]string{soundcloud.ExtraRedirect: soundcloud.RedirectURI}, InSearch: true,
	}

	added, err := accounts.Add(ctx, sess.Store, creds, &acct, map[string]secrets.Secret{
		soundcloud.FieldClientID:     secrets.New(soundcloudtest.ClientID),
		soundcloud.FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
		soundcloud.FieldRefreshToken: secrets.New(fake.Issue()),
	})
	require.NoError(t, err)

	log := zerolog.Nop()
	registry := sources.NewRegistry()

	list := registerSoundCloud(ctx, sess.Store, registry, creds, fake.Client(), &log)
	require.Len(t, list, 1)

	src := list[0]
	require.NoError(t, src.Err)
	assert.Equal(t, "SoundCloud", src.Name)
	assert.Equal(t, remote.Key(&added), src.Key)
	assert.True(t, src.PlaylistsOnly)
	assert.Equal(t, "soundcloud.com", src.Host)

	page, err := src.Lists.Playlists(ctx, sources.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 5, page.Total)

	down := registerSoundCloud(ctx, sess.Store, sources.NewRegistry(), nil, fake.Client(), &log)
	require.Len(t, down, 1)
	assert.Equal(t, StatusSignIn, down[0].Status)

	_, err = sources.NewRegistry().Open(ctx, &playback.Item{Source: down[0].Key, Ref: "soundcloud:tracks:1"})
	require.ErrorIs(t, err, sources.ErrUnknownSource)

	assert.Equal(t, "work", soundcloudName("work"))
}
