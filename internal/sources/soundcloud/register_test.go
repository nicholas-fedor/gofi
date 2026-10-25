// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"bytes"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// TestRegister covers registering the source of a SoundCloud account, which lists its playlists,
// and the same account while no secrets store is open, which comes back with a reason that asks
// to sign in again and registers nothing.
func TestRegister(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	fake := soundcloudtest.New(t, nil)
	db := openDB(t)
	creds := secretstest.NewMemory()

	acct := accounts.Account{
		Added: time.Time{}, Kind: accounts.KindSoundCloud, Name: "soundcloud", URL: Home, User: "nick",
		Extra: map[string]string{ExtraRedirect: RedirectURI}, InSearch: true,
	}

	added, err := accounts.Add(ctx, db, creds, &acct, map[string]secrets.Secret{
		FieldClientID:     secrets.New(soundcloudtest.ClientID),
		FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
		FieldRefreshToken: secrets.New(fake.Issue()),
	})
	require.NoError(t, err)

	_, err = accounts.Add(ctx, db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "youtube", URL: "https://www.youtube.com", InSearch: true,
	}, nil)
	require.NoError(t, err)

	log := zerolog.Nop()
	registry := sources.NewRegistry()

	conns := Register(ctx, db, registry, creds, fake.Client(), "", &log)
	require.Len(t, conns, 1, "the YouTube source is left out")

	conn := conns[0]
	require.NoError(t, conn.Err)
	assert.Equal(t, added.Key(), conn.Acct.Key())

	page, err := conn.Source.Playlists(ctx, media.ListQuery{Offset: 0, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, 5, page.Total)

	_, err = open.New(registry, nil, nil).Open(ctx, &playback.Item{Source: added.Key(), Ref: ""})
	require.NotErrorIs(t, err, sources.ErrUnknownSource)

	down := Register(ctx, db, sources.NewRegistry(), nil, fake.Client(), "", &log)
	require.Len(t, down, 1)
	assert.Nil(t, down[0].Source)
	assert.Equal(t, accounts.StatusSignIn, accounts.StatusOf(down[0].Err))
}

// TestRegisterListFails covers a database whose accounts cannot be listed, which registers
// nothing and logs why.
func TestRegisterListFails(t *testing.T) {
	t.Parallel()

	db := openDB(t)
	require.NoError(t, db.Close())

	var logged bytes.Buffer

	log := zerolog.New(&logged)

	assert.Empty(t, Register(t.Context(), db, sources.NewRegistry(), nil, nil, "", &log))
	assert.Contains(t, logged.String(), "SoundCloud is off")
}
