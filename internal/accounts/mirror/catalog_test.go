// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestAlbums covers the album listing of a copy:
//   - it lists in the orders the local files list in, either way and a page at a time, with the
//     total.
//   - an artist, a genre, or a decade narrows it.
//   - an order a copy cannot list in, such as by plays, is refused.
//   - each album has the source's key and what the server said of it.
func TestAlbums(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	albums := albumsOf(3)
	copied(t, s, server, albums, nil)

	c := s.Catalog(source.Origin{Key: server})

	byName, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 2, Limit: 3, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, 12, byName.Total)
	assert.Equal(t, albums[2:5], byName.Items, "the third to fifth albums by title, whole")

	newest, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortAdded})
	require.NoError(t, err)
	assert.Equal(t, "Album 11", newest.Items[0].Title)

	oldest, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortYear, Reversed: false})
	require.NoError(t, err)
	assert.Equal(t, 1990, oldest.Items[0].Year)

	past, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 50, Limit: 5, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.Equal(t, 12, past.Total)

	ofArtist, err := c.Albums(t.Context(), catalog.AlbumQuery{Artist: "ar-1", Offset: 0, Limit: 10, Sort: catalog.SortYear})
	require.NoError(t, err)
	assert.Equal(t, 4, ofArtist.Total)
	assert.Equal(t, albums[4:8], ofArtist.Items)

	pastArtist, err := c.Albums(t.Context(), catalog.AlbumQuery{Artist: "ar-1", Offset: 9, Limit: 10, Sort: catalog.SortYear})
	require.NoError(t, err)
	assert.Empty(t, pastArtist.Items)
	assert.Equal(t, 4, pastArtist.Total)

	for name, query := range map[string]catalog.AlbumQuery{
		"an artist no album is filed under": {Artist: "ar-guest", Offset: 0, Limit: 10, Sort: catalog.SortYear},
		"a genre":                           {Genre: "Jazz", Offset: 0, Limit: 2, Sort: catalog.SortName},
		"a decade":                          {Decade: 1990, Offset: 0, Limit: 20, Sort: catalog.SortName},
	} {
		_, err = c.Albums(t.Context(), query)
		require.ErrorIs(t, err, ErrNoCopy, name)
	}

	_, err = c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortPlays})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort)
}

// TestAlbumsAddedOrder covers the order by when an album was added. It is the order the server
// listed its newest albums in, whatever times the server gave. It runs the other way too.
func TestAlbumsAddedOrder(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)

	fill, err := s.Fill(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	require.NoError(t, fill.Albums(t.Context(), []catalog.Album{
		{Source: server, Ref: "al-b", Title: "Second Listed", Added: time.Unix(900, 0)},
		{Source: server, Ref: "al-c", Title: "Third Listed", Added: time.Time{}},
	}))
	require.NoError(t, fill.Albums(t.Context(), []catalog.Album{
		{Source: server, Ref: "al-a", Title: "Last Listed", Added: time.Unix(5000, 0)},
	}))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))

	c := s.Catalog(source.Origin{Key: server})

	newest, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 5, Sort: catalog.SortAdded})
	require.NoError(t, err)
	require.Len(t, newest.Items, 3)
	assert.Equal(t, []string{"al-b", "al-c", "al-a"}, []string{newest.Items[0].Ref, newest.Items[1].Ref, newest.Items[2].Ref})
	assert.Equal(t, time.Unix(900, 0), newest.Items[0].Added, "an album keeps the time the server gave")
	assert.True(t, newest.Items[1].Added.IsZero())

	oldest, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 1, Sort: catalog.SortAdded, Reversed: true})
	require.NoError(t, err)
	assert.Equal(t, "al-a", oldest.Items[0].Ref)
}

// TestArtists covers the artists of a copy, which are the album artists its albums name, each with
// its album count, listed by name or by albums, a page at a time. A page past the end still counts
// them.
func TestArtists(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	albums := albumsOf(3)
	albums = append(albums, catalog.Album{Source: server, Ref: "al-loose", Title: "Loose", Artist: "", ArtistRef: ""})
	copied(t, s, server, albums, nil)

	c := s.Catalog(source.Origin{Key: server})

	artists, err := c.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 2, Sort: catalog.ArtistName})
	require.NoError(t, err)
	assert.Equal(t, 3, artists.Total, "an album that names no artist adds none")
	assert.Equal(t, []catalog.Artist{
		{Source: server, Ref: "ar-0", Name: "Artist 0", Albums: 4},
		{Source: server, Ref: "ar-1", Name: "Artist 1", Albums: 4},
	}, artists.Items)

	reversed, err := c.Artists(t.Context(), catalog.ArtistQuery{Offset: 0, Limit: 1, Sort: catalog.ArtistName, Reversed: true})
	require.NoError(t, err)
	assert.Equal(t, "Artist 2", reversed.Items[0].Name)

	past, err := c.Artists(t.Context(), catalog.ArtistQuery{Offset: 9, Limit: 2})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
	assert.Equal(t, 3, past.Total)
}

// TestCopyKeys covers the keys a copy sorts names by.
//
// A name sorts under the sort title its server sends, or else without a leading article, for the albums by
// name and by artist, and for the tracks by title. The server's sort title for The Wall is Wall, which
// puts it after Blue, and The Beatles sort under B.
func TestCopyKeys(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	albums := []catalog.Album{
		{Source: server, Ref: "al-1", Title: "The Wall", SortTitle: "Wall", Artist: "Pink Floyd", Tracks: 1},
		{Source: server, Ref: "al-2", Title: "Abbey Road", Artist: "The Beatles", Tracks: 1},
		{Source: server, Ref: "al-3", Title: "Blue", Artist: "Joni Mitchell", Tracks: 1},
	}

	fill, err := s.Fill(t.Context(), source.Origin{Key: server}, Albums)
	require.NoError(t, err)
	require.NoError(t, fill.Albums(t.Context(), albums))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))

	fill, err = s.Fill(t.Context(), source.Origin{Key: server}, Tracks)
	require.NoError(t, err)
	require.NoError(t, fill.Tracks(t.Context(), []catalog.DatedTrack{
		{SortTitle: "Wish You Were Here", Track: catalog.Track{Source: server, Ref: "t-1", Title: "A Wish"}},
		{Track: catalog.Track{Source: server, Ref: "t-2", Title: "The Come Together"}},
		{Track: catalog.Track{Source: server, Ref: "t-3", Title: "Blue"}},
	}))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))

	c := s.Catalog(source.Origin{Key: server})
	albumTitles := func(listed []catalog.Album) []string {
		titles := make([]string, 0, len(listed))
		for i := range listed {
			titles = append(titles, listed[i].Title)
		}

		return titles
	}

	byName, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 10, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, []string{"Abbey Road", "Blue", "The Wall"}, albumTitles(byName.Items))

	byArtist, err := c.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 10, Sort: catalog.SortArtist})
	require.NoError(t, err)
	assert.Equal(t, []string{"Abbey Road", "Blue", "The Wall"}, albumTitles(byArtist.Items))

	tracks, err := c.Tracks(t.Context(), catalog.TrackQuery{Offset: 0, Limit: 10, Sort: catalog.TrackTitle})
	require.NoError(t, err)

	titles := make([]string, 0, len(tracks.Items))
	for i := range tracks.Items {
		titles = append(titles, tracks.Items[i].Title)
	}

	assert.Equal(t, []string{"Blue", "The Come Together", "A Wish"}, titles)
}

// TestCheckedClockBack covers albums read again when the clock does not move on. A listing kept from before the
// reading is still read again.
func TestCheckedClockBack(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// name names the case.
		name string
		// title is the album's title at the second reading. An empty title leaves the album as it was.
		title string
		// step is how far the clock moves between the readings.
		step time.Duration
	}{
		{name: "a new copy a second back", title: "Renamed", step: -time.Second},
		{name: "a new copy in the same second", title: "Renamed", step: 0},
		{name: "unchanged albums a second back", title: "", step: -time.Second},
		{name: "unchanged albums in the same second", title: "", step: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, _ := newStore(t)
			now := time.Unix(5000, 0)
			s.now = func() time.Time { return now }

			lib := newLibrary(1, "")
			copies := s.Catalog(source.Origin{Key: server})

			_, err := s.Sync(t.Context(), source.Origin{Key: server}, lib)
			require.NoError(t, err)

			before, err := copies.checked(t.Context())
			require.NoError(t, err)

			now = now.Add(tt.step)

			if tt.title != "" {
				lib.set(func(l *library) { l.albums[0].Title = tt.title })
			}

			_, err = s.Sync(t.Context(), source.Origin{Key: server}, lib)
			require.NoError(t, err)

			after, err := copies.checked(t.Context())
			require.NoError(t, err)
			assert.NotEqual(t, before, after)
		})
	}
}
