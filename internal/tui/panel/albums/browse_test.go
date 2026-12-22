// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// shelfState returns the Albums view of the board's local albums with the first page loaded, and a
// source that lists its genres and decades.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the view.
//   - *library.AlbumsBrowser: the browser of the local files.
//   - *fakeLineup: the lineup it lists under.
func shelfState(t *testing.T) (*State, *library.AlbumsBrowser, *fakeLineup) {
	t.Helper()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s, lineup := newState(t, files, files)
	lineup.list[0].Genres = func(context.Context) ([]string, error) { return []string{"Ambient", "Trip hop"}, nil }
	lineup.list[0].Decades = func(context.Context) ([]int, error) { return []int{2000, 1990}, nil }

	settle(t, s, s.load())

	return s, files, lineup
}

// TestShelfMenus covers browsing by genre and decade from the sort menu:
//   - Genre… and Decade… follow the orders, below the rule.
//   - Genre… asks the source for its genres, whose menu opens in the sort menu's place with Any
//     genre first, then a rule.
//   - a genre lists its albums, which the breadcrumb ends with, and the sort menu lists the orders
//     again.
//   - Decade… does the same for a decade, in place of the genre.
//   - esc lists every album again.
func TestShelfMenus(t *testing.T) {
	t.Parallel()

	s, files, _ := shelfState(t)
	menu := sorts{state: s}
	offered := len(s.order.all.Menu())

	assert.Equal(t, []string{caption.GenreMenuLabel, caption.DecadeMenuLabel}, menu.Names()[offered:])
	assert.Equal(t, offered, menu.Rule())

	settle(t, s, menu.Sort(offered))
	require.True(t, s.pickers.Menu(), "the menu of genres opens")
	assert.Equal(t, []string{caption.AnyGenreLabel, "Ambient", "Trip hop"}, menu.Names())
	assert.Equal(t, 1, menu.Rule())
	assert.Equal(t, 0, menu.InUse())

	settle(t, s, menu.Sort(2))
	assert.Equal(t, menuOrders, s.shelf.menu)
	assert.Equal(t, []string{title, "Trip hop"}, s.Crumbs())
	assert.Equal(t, "Trip hop", files.Queries[len(files.Queries)-1].Genre)
	assert.Len(t, slices.Collect(s.albums.All()), 4, "the board holds four trip hop albums")

	settle(t, s, menu.Sort(offered+1))
	assert.Equal(t, []string{caption.AnyDecadeLabel, "2000s", "1990s"}, menu.Names())
	settle(t, s, menu.Sort(2))
	assert.Equal(t, []string{title, "1990s"}, s.Crumbs())
	assert.Equal(t, catalog.AlbumQuery{Decade: 1990, Limit: catalog.DefaultPageSize, Sort: catalog.SortAdded},
		files.Queries[len(files.Queries)-1])

	// The pickers close the menu as they choose, which the calls above go around.
	s.pickers.Close()

	cmd, ok := s.Key(keymap.Esc, "")
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, []string{title}, s.Crumbs(), "esc lists every album")
}

// TestShelfAnyAndArtist covers Any, which lists every album, an artist's albums, which replace a
// genre, and the favorites toggle, which a genre turns off.
func TestShelfAnyAndArtist(t *testing.T) {
	t.Parallel()

	s, _, _ := shelfState(t)
	menu := sorts{state: s}
	offered := len(s.order.all.Menu())

	settle(t, s, s.toggleFavorites())
	require.True(t, s.listsFavorites())

	settle(t, s, menu.Sort(offered))
	settle(t, s, menu.Sort(1))
	assert.False(t, s.listsFavorites(), "a genre lists every album of it")

	settle(t, s, menu.Sort(offered))
	assert.Equal(t, 1, menu.InUse(), "the genre listed is in use")
	assert.Nil(t, menu.Sort(1), "the genre listed lists again for nothing")

	settle(t, s, menu.Sort(offered))
	settle(t, s, menu.Sort(0))
	assert.False(t, s.shelf.filtered(), "Any lists every album")

	settle(t, s, menu.Sort(offered))
	settle(t, s, menu.Sort(1))

	cmd, _ := s.Update(view.OpenArtistMsg{Artist: catalog.Artist{Ref: "air", Name: "Air"}})
	settle(t, s, cmd)
	assert.False(t, s.shelf.filtered(), "an artist's albums replace the genre's")
}

// TestShelfLanding covers the genres or decades as they land. A failure sets the source's status
// and opens no menu. An answer of an old generation is dropped. A menu that closes lists the orders
// again.
func TestShelfLanding(t *testing.T) {
	t.Parallel()

	s, _, lineup := shelfState(t)

	s.landShelves(&shelvesMsg{Err: errRefused, Key: lineup.list[0].Key, Gen: lineup.gen, Menu: menuGenres})
	assert.False(t, s.pickers.Menu())
	require.ErrorIs(t, lineup.reports[len(lineup.reports)-1].err, errRefused)

	s.landShelves(&shelvesMsg{Key: lineup.list[0].Key, Gen: lineup.gen - 1, Genres: []string{"Jazz"}, Menu: menuGenres})
	assert.False(t, s.pickers.Menu(), "an old answer is dropped")

	s.landShelves(&shelvesMsg{Key: lineup.list[0].Key, Gen: lineup.gen, Genres: []string{"Jazz"}, Menu: menuGenres})
	require.True(t, s.pickers.Menu())

	_, ok := s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.Equal(t, menuOrders, s.shelf.menu, "esc closes the menu, which lists the orders again")

	lineup.list[0].Genres = nil
	assert.Nil(t, s.askShelves(menuGenres), "a source that lists no genres is not asked")
}
