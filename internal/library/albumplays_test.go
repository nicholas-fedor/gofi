// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// shelf is a browser of albums held in memory, in name order, which records the queries it gets.
type shelf struct {
	source.Browser

	// albums are the albums, in name order.
	albums []catalog.Album
	// queries are the queries the shelf got, in order.
	queries []catalog.AlbumQuery
}

// counted counts the plays of a source's albums from a table, or fails.
type counted struct {
	// err is the failure, or nil.
	err error
	// plays are the plays by album ref.
	plays map[string]int
}

// errCount is the failure counted gives.
var errCount = errors.New("count failed")

// Albums returns a page of the albums, with how many the shelf holds.
//
// Parameters:
//   - query: the page asked for, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: always nil.
func (s *shelf) Albums(_ context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	s.queries = append(s.queries, query)

	return catalog.Page[catalog.Album]{
		Items: catalog.PageItems(s.albums, query.Offset, query.Limit), Total: len(s.albums),
	}, nil
}

// AlbumPlays returns the plays, or the failure.
//
// Returns:
//   - map[string]int: the plays by album.
//   - error: the failure set.
func (c counted) AlbumPlays(context.Context, string) (map[string]int, error) {
	if c.err != nil {
		return nil, c.err
	}

	return c.plays, nil
}

// shelfOf returns a shelf of n albums named Album 0000 onward, each its own ref.
//
// Parameters:
//   - n: how many albums the shelf holds.
//
// Returns:
//   - *shelf: the shelf.
func shelfOf(n int) *shelf {
	albums := make([]catalog.Album, 0, n)
	for i := range n {
		name := fmt.Sprintf("Album %04d", i)
		albums = append(albums, catalog.Album{Source: "local", Ref: name, Title: name})
	}

	return &shelf{Browser: nil, albums: albums, queries: nil}
}

// TestCountPlays covers a source that gains the most played order after the year, both ways, and
// one with no year order, which gains it last. A source with the order already keeps its orders.
func TestCountPlays(t *testing.T) {
	t.Parallel()

	conn := source.Connection{
		Key:        "local",
		Sorts:      []catalog.AlbumSort{catalog.SortAdded, catalog.SortYear, catalog.SortGenre},
		Reversible: []catalog.AlbumSort{catalog.SortAdded},
	}
	CountPlays(&conn, counted{err: nil, plays: nil}, catalog.DefaultArticles)

	assert.Equal(t, []catalog.AlbumSort{catalog.SortAdded, catalog.SortYear, catalog.SortPlays, catalog.SortGenre},
		conn.Sorts)
	assert.Equal(t, []catalog.AlbumSort{catalog.SortAdded, catalog.SortPlays}, conn.Reversible)

	played, ok := conn.Browser.(*PlayedAlbums)
	require.True(t, ok)
	assert.Equal(t, "local", played.Source)

	kept := []catalog.AlbumSort{catalog.SortPlays, catalog.SortName}
	assert.Equal(t, kept, withPlays(kept))
}

// TestPlayedAlbums covers the most played order over a source of 1,200 albums.
//
// It reads every album, asking for 500 and then for the rest at once, and lists the most played
// first, or last when run the other way. Albums of as many plays sort by title. Any other order is
// the source's own.
func TestPlayedAlbums(t *testing.T) {
	t.Parallel()

	albums := shelfOf(1_200)
	played := &PlayedAlbums{
		Browser: albums, Counts: counted{err: nil, plays: map[string]int{"Album 0700": 9, "Album 0003": 4}},
		Source: "local", Articles: catalog.DefaultArticles,
	}

	page, err := played.Albums(t.Context(), catalog.AlbumQuery{Limit: 3, Sort: catalog.SortPlays, Genre: "Rock"})
	require.NoError(t, err)
	assert.Equal(t, 1_200, page.Total)
	assert.Equal(t, []string{"Album 0700", "Album 0003", "Album 0000"}, titles(page.Items))

	require.Len(t, albums.queries, 2)
	assert.Equal(t, catalog.AlbumQuery{Genre: "Rock", Offset: 0, Limit: everyPage, Sort: catalog.SortName},
		albums.queries[0])
	assert.Equal(t, catalog.AlbumQuery{Genre: "Rock", Offset: 500, Limit: 700, Sort: catalog.SortName},
		albums.queries[1])

	page, err = played.Albums(t.Context(), catalog.AlbumQuery{Limit: 2, Sort: catalog.SortPlays, Reversed: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"Album 0000", "Album 0001"}, titles(page.Items))

	albums.queries = nil

	page, err = played.Albums(t.Context(), catalog.AlbumQuery{Limit: 2, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, []string{"Album 0000", "Album 0001"}, titles(page.Items))
	assert.Len(t, albums.queries, 1, "another order is the source's own")
}

// TestPlayedAlbumsFails covers the refusal of a page of zero albums, and the failure to count the
// plays.
func TestPlayedAlbumsFails(t *testing.T) {
	t.Parallel()

	played := &PlayedAlbums{
		Browser: shelfOf(3), Counts: counted{err: errCount, plays: nil}, Source: "local", Articles: catalog.DefaultArticles,
	}

	_, err := played.Albums(t.Context(), catalog.AlbumQuery{Limit: 0, Sort: catalog.SortPlays})
	require.ErrorIs(t, err, catalog.ErrBadAlbumQuery)

	_, err = played.Albums(t.Context(), catalog.AlbumQuery{Limit: 2, Sort: catalog.SortPlays})
	require.ErrorIs(t, err, errCount)
}

// titles returns the titles of albums, in order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the titles.
func titles(albums []catalog.Album) []string {
	return catalog.Convert(albums, func(album *catalog.Album) string { return album.Title })
}
