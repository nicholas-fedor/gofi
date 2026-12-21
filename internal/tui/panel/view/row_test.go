// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestRowOf covers a row of a kind, which has no value yet.
func TestRowOf(t *testing.T) {
	t.Parallel()

	row := RowOf(favorites.KindAlbum)

	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Nil(t, row.Item)
	assert.Nil(t, row.Station)
	assert.Empty(t, row.Album.Title)
}

// TestItemRow covers the row of a queue item. A radio stream gives a station's row, and any other
// item a track's. The row has its own copy of the item.
func TestItemRow(t *testing.T) {
	t.Parallel()

	track := queue.Item{Source: source.LocalKey, Ref: "/music/angel.flac", Title: "Angel"}
	stream := queue.Item{Source: source.RadioKey, Ref: "https://radio", Title: "Groove Salad"}

	row := ItemRow(&track)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	require.NotNil(t, row.Item)
	assert.Equal(t, "Angel", row.Item.Title)

	track.Title = "changed"
	assert.Equal(t, "Angel", row.Item.Title, "the row keeps its own copy")

	assert.Equal(t, favorites.KindStation, ItemRow(&stream).Kind)
}

// TestPlayingRow covers the row of what plays, and no row while nothing is current.
func TestPlayingRow(t *testing.T) {
	t.Parallel()

	track := queue.Item{Source: source.LocalKey, Ref: "/music/angel.flac", Title: "Angel"}
	st := playback.State{Queue: []queue.Entry{{Item: track, ID: 1}}, Current: 1}

	row, ok := PlayingRow(&st)
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	require.NotNil(t, row.Item)
	assert.Equal(t, "Angel", row.Item.Title)

	_, ok = PlayingRow(&playback.State{})
	assert.False(t, ok, "nothing is current")
}

// TestRowSong covers the track of a row. That is a track row's own, a queue item's as a track of
// its source, and none for a station or a row of another kind.
func TestRowSong(t *testing.T) {
	t.Parallel()

	item := queue.Item{Source: source.LocalKey, Ref: "/music/angel.flac", Title: "Angel", AlbumRef: "mezzanine"}
	stream := queue.Item{Source: source.RadioKey, Ref: "https://radio", Title: "Groove Salad"}

	track, ok := new(ItemRow(&item)).Song()
	require.True(t, ok)
	assert.Equal(t, "mezzanine", track.AlbumRef)

	row := RowOf(favorites.KindTrack)
	row.Track = catalog.Track{Source: source.LocalKey, Ref: "/music/roads.flac", Title: "Roads"}

	track, ok = row.Song()
	require.True(t, ok)
	assert.Equal(t, "Roads", track.Title)

	_, ok = new(ItemRow(&stream)).Song()
	assert.False(t, ok, "a station")

	_, ok = new(RowOf(favorites.KindAlbum)).Song()
	assert.False(t, ok, "an album")

	_, ok = new(RowOf(favorites.KindTrack)).Song()
	assert.False(t, ok, "a track with no ref")
}

// TestRowTitle covers the title each kind of row gives its context menu.
func TestRowTitle(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		// row is what the view's cursor is on.
		row Row
		// want is its title.
		want string
	}{
		"favorite": {row: Row{Favorite: &favorites.Favorite{Title: "Mezzanine"}}, want: "Mezzanine"},
		"play":     {row: Row{Play: &history.Play{Title: "Angel"}}, want: "Angel"},
		"item":     {row: Row{Item: &queue.Item{Title: "Teardrop"}}, want: "Teardrop"},
		"station":  {row: Row{Station: &stations.Station{Name: "FIP"}}, want: "FIP"},
		"found":    {row: Row{Found: &directory.Station{Name: "NTS"}}, want: "NTS"},
		"track":    {row: Row{Track: catalog.Track{Title: "Exchange"}}, want: "Exchange"},
		"album":    {row: Row{Album: catalog.Album{Title: "Blue Lines"}}, want: "Blue Lines"},
		"artist":   {row: Row{Artist: catalog.Artist{Name: "Portishead"}}, want: "Portishead"},
		"nothing":  {row: Row{}, want: ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.row.Title())
		})
	}
}

// TestRowCopyEntry covers what each kind of row copies.
//
// A track and an album copy Artist - Title, or the title alone without an artist, and an artist its
// name. A station the user added, one Browse found, and a queued one take Copy address, for the
// stream address. A favorite or a play of a station, and a row that holds nothing, have no entry.
func TestRowCopyEntry(t *testing.T) {
	t.Parallel()

	const stream = "https://icecast.radiofrance.fr/fip-hifi.aac"

	queued := RowOf(favorites.KindStation)
	queued.Item = &queue.Item{Source: source.RadioKey, Ref: stream, Title: "FIP"}

	tests := map[string]struct {
		// row is what the view's cursor is on.
		row Row
		// label is the entry's label, or "" for no entry.
		label string
		// text is what the entry copies.
		text string
	}{
		"track": {
			row:   Row{Kind: favorites.KindTrack, Track: catalog.Track{Title: "Teardrop", Artist: "Massive Attack"}},
			label: "Copy", text: "Massive Attack - Teardrop",
		},
		"track without an artist": {
			row: Row{Kind: favorites.KindTrack, Track: catalog.Track{Title: "Untitled"}}, label: "Copy", text: "Untitled",
		},
		"album": {
			row:   Row{Kind: favorites.KindAlbum, Album: catalog.Album{Title: "Dummy", Artist: "Portishead"}},
			label: "Copy", text: "Portishead - Dummy",
		},
		"artist": {
			row: Row{Kind: favorites.KindArtist, Artist: catalog.Artist{Name: "Björk"}}, label: "Copy", text: "Björk",
		},
		"favorite album": {
			row: Row{
				Kind: favorites.KindAlbum, Favorite: &favorites.Favorite{Title: "Mezzanine", Artist: "Massive Attack"},
			},
			label: "Copy", text: "Massive Attack - Mezzanine",
		},
		"favorite artist": {
			row:   Row{Kind: favorites.KindArtist, Favorite: &favorites.Favorite{Title: "Air", Artist: "Air"}},
			label: "Copy", text: "Air",
		},
		"play": {
			row:   Row{Kind: favorites.KindTrack, Play: &history.Play{Title: "Angel", Artist: "Massive Attack"}},
			label: "Copy", text: "Massive Attack - Angel",
		},
		"queued track": {
			row:   ItemRow(&queue.Item{Ref: "/music/a.flac", Title: "Roads", Artist: "Portishead"}),
			label: "Copy", text: "Portishead - Roads",
		},
		"queued station": {row: queued, label: "Copy address", text: stream},
		"station": {
			row:   Row{Kind: favorites.KindStation, Station: &stations.Station{Name: "FIP", URL: stream}},
			label: "Copy address", text: stream,
		},
		"found": {
			row:   Row{Kind: favorites.KindStation, Found: &directory.Station{Name: "dublab", URL: "https://dublab.example/live"}},
			label: "Copy address", text: "https://dublab.example/live",
		},
		"favorite station": {
			row: Row{Kind: favorites.KindStation, Favorite: &favorites.Favorite{Title: "FIP", Kind: favorites.KindStation}},
		},
		"play of a station": {row: Row{Kind: favorites.KindStation, Play: &history.Play{Title: "FIP"}}},
		"nothing":           {row: Row{}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			entry, ok := tt.row.CopyEntry()
			require.Equal(t, tt.label != "", ok)

			if ok {
				assert.Equal(t, menu.ContextItem{Ask: ask.CopyMsg{Text: tt.text}, Label: tt.label, Key: ""}, entry)
			}
		})
	}
}

// TestRowSubject covers what a row's favorite is made of.
//
// The subject has every field of the row but Found. A play becomes its queue item with the play's
// Ref, which for a station's play is the station's ID. The subject of a station that Browse found
// has the row's kind alone.
func TestRowSubject(t *testing.T) {
	t.Parallel()

	fav := favorites.Favorite{Source: source.LocalKey, Ref: "/music/a.flac", Title: "A", Kind: favorites.KindTrack}
	item := queue.Item{Source: source.LocalKey, Ref: "/music/b.flac", Title: "B"}
	station := stations.Station{ID: 7, Name: "NTS Radio 1"}
	artist := catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air"}
	album := catalog.Album{Source: source.LocalKey, Ref: "mezzanine", Title: "Mezzanine", Artist: "Massive Attack"}
	track := catalog.Track{Source: source.LocalKey, Ref: "/music/c.flac", Title: "C"}

	row := RowOf(favorites.KindStation)
	row.Favorite, row.Item, row.Station = &fav, &item, &station
	row.Artist, row.Album, row.Track = artist, album, track
	row.Play = &history.Play{
		Source: source.RadioKey, Ref: "1", Title: "NTS Radio 1", Artist: "Floating Points", Album: "Promises",
		AlbumRef: "promises", Year: 2021, Duration: time.Minute,
	}
	row.Found = &directory.Station{UUID: "u", Name: "dublab", URL: "https://dublab.example/live"}

	assert.Equal(t, favorites.Subject{
		Favorite: &fav,
		Play: &queue.Item{
			Source: source.RadioKey, Ref: "1", Title: "NTS Radio 1", Artist: "Floating Points", Album: "Promises",
			AlbumRef: "promises", Year: 2021, Duration: time.Minute,
		},
		Item: &item, Station: &station, Artist: artist, Album: album, Track: track, Kind: favorites.KindStation,
	}, row.Subject())

	found := RowOf(favorites.KindStation)
	found.Found = row.Found

	assert.Equal(t, favorites.Subject{Kind: favorites.KindStation}, found.Subject())
}

// TestTrackRows covers the rows of tracks, one track's row each in order, and none for no tracks.
func TestTrackRows(t *testing.T) {
	t.Parallel()

	tracks := []catalog.Track{{Title: "Teardrop"}, {Title: "Angel"}}
	rows := TrackRows(tracks)

	require.Len(t, rows, 2)
	assert.Equal(t, favorites.KindTrack, rows[1].Kind)
	assert.Equal(t, "Angel", rows[1].Title())
	assert.Nil(t, TrackRows(nil))
}
