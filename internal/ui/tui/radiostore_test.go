// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
)

// TestRadioStore covers the stored stations becoming rows by name, with the details the user
// gave and the stream reported filled in, the rest blank, and the decoder following the codec
// and whether ffmpeg is installed. A closed store fails the listing, and no store lists nothing.
func TestRadioStore(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	lister := radioStore{db: db, favs: nil, ff: nil}

	none, err := lister.Stations(t.Context())
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = stations.AddDetailed(t.Context(), db, "KEXP 90.3", "https://kexp.example/stream",
		stations.Details{Genre: "Indie / alternative", Country: "us"})
	require.NoError(t, err)

	_, err = stations.Add(t.Context(), db, "FIP", "https://fip.example/stream.mp3")
	require.NoError(t, err)

	_, err = stations.Add(t.Context(), db, "Radio Paradise", "https://rp.example/flac")
	require.NoError(t, err)

	require.NoError(t, stations.Fill(t.Context(), db, "https://kexp.example/stream", playback.Stream{
		Name: "KEXP", Genre: "Eclectic", Description: "Where the music matters",
		Format: playback.Format{Codec: "AAC", BitDepth: 0, SampleRate: 0, Bitrate: 160}, Variable: false, ICY: true,
	}))
	require.NoError(t, stations.Fill(t.Context(), db, "https://rp.example/flac", playback.Stream{
		Name: "", Genre: "", Description: "",
		Format: playback.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900}, Variable: true, ICY: false,
	}))

	rows, err := lister.Stations(t.Context())
	require.NoError(t, err)

	for i := range rows {
		assert.Positive(t, rows[i].ID, "a station keeps its ID")
		assert.False(t, rows[i].Added.IsZero(), "a station keeps when it was added")

		rows[i].ID, rows[i].Added = 0, time.Time{}
	}

	assert.Equal(t, []radio.Station{
		{
			Name: "FIP", URL: "https://fip.example/stream.mp3", Genre: "", Codec: "", Country: "", Kbps: 0,
			Decoder: audio.DecoderUnknown, Variable: false,
		},
		{
			Name: "KEXP 90.3", URL: "https://kexp.example/stream", Genre: "Indie / alternative", Codec: "AAC",
			Country: "US", Kbps: 160, Decoder: audio.DecoderNeedsFFmpeg, Variable: false,
		},
		{
			Name: "Radio Paradise", URL: "https://rp.example/flac", Genre: "", Codec: "FLAC", Country: "", Kbps: 900,
			Decoder: audio.DecoderNative, Variable: true,
		},
	}, rows, "the user's genre stays over the stream's, and AAC needs ffmpeg without it")

	withFFmpeg, err := radioStore{db: db, favs: nil, ff: &audio.FFmpeg{}}.Stations(t.Context())
	require.NoError(t, err)
	require.Len(t, withFFmpeg, len(rows))
	assert.Equal(t, audio.DecoderFFmpeg, withFFmpeg[1].Decoder, "ffmpeg decodes AAC once it is installed")

	require.NoError(t, db.Close())

	_, err = lister.Stations(t.Context())
	require.Error(t, err, "a closed store fails the listing")

	rows, err = radioStore{db: nil, favs: nil, ff: nil}.Stations(t.Context())
	require.NoError(t, err)
	assert.Empty(t, rows, "a model without a store lists no stations")
}

// TestRadioStoreFavorites covers the favorite stations, which the listing marks and lists first,
// each group by name, and a favorites query that fails, which fails the listing.
func TestRadioStoreFavorites(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	names := []string{"dublab", "FIP", "NTS Radio 1"}
	added := make([]stations.Station, 0, len(names))

	for _, name := range names {
		station, addErr := stations.Add(t.Context(), db, name, "https://"+strings.ReplaceAll(name, " ", "")+".example/s")
		require.NoError(t, addErr)

		added = append(added, station)
	}

	favs := favorites.NewLibrary(db)

	for _, at := range []int{2, 1} {
		fav := favorites.FromStation(&added[at])
		_, err = favs.Add(t.Context(), &fav)
		require.NoError(t, err)
	}

	rows, err := radioStore{db: db, favs: favs, ff: nil}.Stations(t.Context())
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{"FIP", "NTS Radio 1", "dublab"}, []string{rows[0].Name, rows[1].Name, rows[2].Name})
	assert.Equal(t, []bool{true, true, false}, []bool{rows[0].Favorite, rows[1].Favorite, rows[2].Favorite})

	broken := favorites.NewLibrary(db)
	require.NoError(t, db.Close())

	_, err = radioStore{db: db, favs: broken, ff: nil}.favoritesFirst(t.Context(), rows)
	require.Error(t, err, "a favorites query that fails fails the listing")
}
