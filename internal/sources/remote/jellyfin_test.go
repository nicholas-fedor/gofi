// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// TestJellyfinTrack covers an audio item becoming a track, joining several artists and falling
// back to the album artist.
func TestJellyfinTrack(t *testing.T) {
	t.Parallel()

	song := jellyfin.Song{
		ID: "j1", Name: "Teardrop", Album: "Mezzanine", AlbumArtist: "Massive Attack", Container: "mp3",
		DateCreated: "2024-05-01T10:00:00Z", Artists: []string{"Massive Attack", "Elizabeth Fraser"},
		Genres: []string{"Trip hop", "Electronic"}, RunTimeTicks: 3290000000, IndexNumber: 3,
		ParentIndexNumber: 1, ProductionYear: 1998,
	}

	track := jellyfinTrack(&song)
	assert.Equal(t, "Massive Attack, Elizabeth Fraser", track.Artist)
	assert.Equal(t, "Trip hop", track.Genre)
	assert.Equal(t, "mp3", track.Codec)
	assert.Equal(t, 329*time.Second, track.Duration)
	assert.Equal(t, "j1", track.Ref)

	song.Artists, song.Genres = nil, nil
	track = jellyfinTrack(&song)
	assert.Equal(t, "Massive Attack", track.Artist)
	assert.Empty(t, track.Genre)
}

// TestNewJellyfinServer covers a server built from complete details, which reports no scan
// state, and the refusals for missing details or a bad URL.
func TestNewJellyfinServer(t *testing.T) {
	t.Parallel()

	acct := accounts.Account{
		Kind: KindJellyfin, Name: "den", URL: "https://jf.example",
		Extra: map[string]string{ExtraJellyfinUser: "u1", ExtraJellyfinDevice: "d1"},
	}
	fields := map[string]secrets.Secret{FieldJellyfinToken: secrets.New("tok")}

	server, err := newJellyfinServer(&acct, fields, httpx.NewClient())
	require.NoError(t, err)
	assert.NotNil(t, server.Source())

	scan, err := server.Scan(t.Context())
	require.NoError(t, err)
	assert.Empty(t, scan.LastScan)

	_, err = newJellyfinServer(&acct, map[string]secrets.Secret{}, httpx.NewClient())
	require.ErrorIs(t, err, ErrMissingDetails)

	bad := acct
	bad.URL = "jf.example"
	_, err = newJellyfinServer(&bad, fields, httpx.NewClient())
	require.ErrorIs(t, err, jellyfin.ErrBadURL)
}
