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
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestRowOf covers a row of a kind, which holds no value yet.
func TestRowOf(t *testing.T) {
	t.Parallel()

	row := RowOf(favorites.KindAlbum)

	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Nil(t, row.Item)
	assert.Nil(t, row.Station)
	assert.Empty(t, row.Album.Title)
}

// TestItemRow covers the row of a queue item: a station's for a radio stream, and a track's for any
// other. The row holds a copy of the item.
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

// TestRowSong covers the track a row holds: a track row's own, a queue item's as a track of its
// source, and none for a station or a row of another kind.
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
		// row is the row.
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

// TestRowSubject covers what a row's favorite is made of.
//
// The subject holds every field of the row but Found. A play becomes its queue item with the
// play's Ref, so a station's play names the station by its ID. A station Browse found holds the
// row's kind alone.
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
