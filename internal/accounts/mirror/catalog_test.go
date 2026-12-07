// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestAlbums covers the album listing of a copy:
//   - it lists in the orders the local files list in, either way, a page at a time, with the total.
//   - an artist, a genre or a decade narrows it.
//   - an order a copy cannot list in, such as by plays, is refused.
//   - each album carries the source's key and what the server said of it.
func TestAlbums(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	albums := albumsOf(3)
	copied(t, s, server, albums, nil)

	c := s.Catalog(server)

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

// TestAlbumsAddedOrder covers the order by when an album was added: it is the order the server
// listed its newest albums in, whatever times the server gave, and it runs the other way too.
func TestAlbumsAddedOrder(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)

	fill, err := s.Fill(t.Context(), server, Albums)
	require.NoError(t, err)
	require.NoError(t, fill.Albums(t.Context(), []catalog.Album{
		{Source: server, Ref: "al-b", Title: "Second Listed", Added: time.Unix(900, 0)},
		{Source: server, Ref: "al-c", Title: "Third Listed", Added: time.Time{}},
	}))
	require.NoError(t, fill.Albums(t.Context(), []catalog.Album{
		{Source: server, Ref: "al-a", Title: "Last Listed", Added: time.Unix(5000, 0)},
	}))
	require.NoError(t, fill.Done(t.Context(), "scan 1", "digest 1"))

	c := s.Catalog(server)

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

// TestArtists covers the artists of a copy: the album artists its albums name, each with its
// album count, by name or by albums, a page at a time. A page past the end still counts them.
func TestArtists(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	albums := albumsOf(3)
	albums = append(albums, catalog.Album{Source: server, Ref: "al-loose", Title: "Loose", Artist: "", ArtistRef: ""})
	copied(t, s, server, albums, nil)

	c := s.Catalog(server)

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
