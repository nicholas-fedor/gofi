// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
)

// TestRadioListing covers what the caller reads of the view:
//   - the cursor and the station under it.
//   - whether they have loaded.
//   - the favorite stations' streams.
func TestRadioListing(t *testing.T) {
	t.Parallel()

	empty := newEmpty(t, time.Now)
	assert.False(t, empty.loaded)

	_, ok := empty.Focused()
	assert.False(t, ok, "an empty list has no station under the cursor")
	assert.Empty(t, empty.favoriteStreams())

	s := radioWith(t, &fakePlayer{}, 27)
	assert.True(t, s.loaded)

	_, _ = s.Key("down", "")
	assert.Equal(t, 1, s.pos.Cursor)

	focused, ok := s.station()
	require.True(t, ok)
	assert.Equal(t, "Radio Paradise · Main Mix", focused.Name)

	assert.Equal(t, boardStations(), s.stations)

	s.stations[0].Favorite, s.stations[4].Favorite = true, true
	assert.Equal(t, map[string]bool{s.stations[0].URL: true, s.stations[4].URL: true}, s.favoriteStreams())
}

// TestRadioFocused covers the row the shared keys act on: the station under the list's cursor as
// the user keeps it, then while Browse shows, the station under its cursor that the directory
// lists. A list with no station and a Browse with none loaded give no row.
func TestRadioFocused(t *testing.T) {
	t.Parallel()

	_, ok := newEmpty(t, time.Now).Focused()
	assert.False(t, ok, "an empty list has no row")

	s, _, _ := browsingRadio(t)
	assert.Empty(t, s.Marked(nil), "the view shows no favorite's mark")
	assert.Nil(t, s.Art(layout.Rect{}), "the view shows no cover")
	assert.Equal(t, []string{title, browse.Title}, s.Crumbs())
	assert.Equal(t, []string{title}, newEmpty(t, time.Now).Crumbs())

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindStation, row.Kind)
	require.NotNil(t, row.Found)
	assert.Nil(t, row.Station)
	assert.Equal(t, radio.BrowseStations()[0].Name, row.Found.Name)

	_, ok = browsingOver(t, nil).Focused()
	assert.False(t, ok, "Browse with no station loaded has no row")

	s.browse.Close()

	row, ok = s.Focused()
	require.True(t, ok)
	assert.Nil(t, row.Found)
	require.NotNil(t, row.Station)

	first := boardStations()[0]
	assert.Equal(t, stations.Station{
		Added: time.Time{}, Name: first.Name, URL: first.URL, Genre: first.Genre, Codec: first.Codec,
		Country: first.Country, Description: "", Homepage: "", UUID: "", ID: first.ID, Kbps: first.Kbps,
		Variable: first.Variable,
	}, *row.Station)
}

// TestStationRows covers the stored stations becoming the Radio view's rows, the favorites first
// and then the others in the stations' order. The details the user gave and the stream reported
// are filled in, and the rest are blank. The decoder follows the codec. The listing fails with a
// closed store or a failed favorites query. Without a lister, none are listed.
func TestStationRows(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	lib := stations.NewLibrary(db)
	deps := &Deps{
		Stations: lib, Favorites: nil, Decoder: func(codec string) ffmpeg.Support { return ffmpeg.SupportFor(codec, nil) },
		Directory: nil, Noter: nil, Adder: nil,
	}

	none, err := stationRows(t.Context(), deps)
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = lib.AddStation(t.Context(), "KEXP 90.3", "https://kexp.example/stream",
		stations.Details{Genre: "Indie / alternative", Country: "us"})
	require.NoError(t, err)

	_, err = lib.AddStation(t.Context(), "FIP", "https://fip.example/stream.mp3", stations.Details{})
	require.NoError(t, err)

	paradise, err := lib.AddStation(t.Context(), "Radio Paradise", "https://rp.example/flac", stations.Details{})
	require.NoError(t, err)

	var failures bytes.Buffer

	log := zerolog.New(&failures)
	heard := stations.NewRecorder(db, &log)
	heard.Record(t.Context(), &queue.Item{Source: source.RadioKey, Ref: "https://kexp.example/stream"}, audio.Live{
		Name: "KEXP", Genre: "Eclectic", Description: "Where the music matters",
		Format: audio.Format{Codec: "AAC", BitDepth: 0, SampleRate: 0, Bitrate: 160}, Variable: false, ICY: true,
	})
	heard.Record(t.Context(), &queue.Item{Source: source.RadioKey, Ref: "https://rp.example/flac"}, audio.Live{
		Name: "", Genre: "", Description: "",
		Format: audio.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900}, Variable: true, ICY: false,
	})
	assert.Empty(t, failures.String(), "each stream's report fills its station")

	rows, err := stationRows(t.Context(), deps)
	require.NoError(t, err)

	for i := range rows {
		assert.Positive(t, rows[i].ID, "a station keeps its ID")

		rows[i].ID = 0
	}

	assert.Equal(t, []listedStation{
		{
			Name: "FIP", URL: "https://fip.example/stream.mp3", Genre: "", Codec: "", Country: "", Kbps: 0,
			Decoder: ffmpeg.SupportUnknown, Variable: false,
		},
		{
			Name: "KEXP 90.3", URL: "https://kexp.example/stream", Genre: "Indie / alternative", Codec: "AAC",
			Country: "US", Kbps: 160, Decoder: ffmpeg.SupportNeedsFFmpeg, Variable: false,
		},
		{
			Name: "Radio Paradise", URL: "https://rp.example/flac", Genre: "", Codec: "FLAC", Country: "", Kbps: 900,
			Decoder: ffmpeg.SupportNative, Variable: true,
		},
	}, rows, "the user's genre stays over the stream's")

	favs := favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat))
	fav := favorites.FromStation(&paradise)
	_, err = favs.Toggle(t.Context(), []favorites.Favorite{fav})
	require.NoError(t, err)

	deps.Favorites = favs

	marked, err := stationRows(t.Context(), deps)
	require.NoError(t, err)
	require.Len(t, marked, 3)
	assert.Equal(t, "Radio Paradise", marked[0].Name, "the favorite station lists first")
	assert.True(t, marked[0].Favorite)
	assert.False(t, marked[1].Favorite)

	gone, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gone.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	broken := favorites.NewLibrary(gone, queuetest.Empty, favorites.NewStoreChecker(gone, os.Stat))
	require.NoError(t, gone.Close())

	deps.Favorites = broken

	_, err = stationRows(t.Context(), deps)
	require.Error(t, err, "a favorites query that fails fails the listing")

	require.NoError(t, db.Close())

	deps.Favorites = nil

	_, err = stationRows(t.Context(), deps)
	require.Error(t, err, "a closed store fails the listing")

	rows, err = stationRows(t.Context(), &Deps{
		Stations: nil, Favorites: nil, Decoder: nil, Directory: nil, Noter: nil, Adder: nil,
	})
	require.NoError(t, err)
	assert.Empty(t, rows, "without a lister, no stations are listed")
}
