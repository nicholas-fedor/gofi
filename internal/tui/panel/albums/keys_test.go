// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// TestKeyMoves covers the movement keys moving the cursor within the listing, page keys included.
// The end key moves the cursor to the last album of the total.
func TestKeyMoves(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.albums.Point(0)

	// steps lists each key with where the cursor should be after it.
	steps := []struct {
		key    string
		cursor int
	}{
		{"j", 1},
		{keymap.Down, 2},
		{"k", 1},
		{"pgdown", 1 + fullRows},
		{"pgup", 1},
		{"G", library.AlbumsCount - 1},
		{"j", library.AlbumsCount - 1},
		{"g", 0},
		{"k", 0},
	}

	for _, step := range steps {
		cmd, ok := s.Key(step.key, "")
		require.True(t, ok, step.key)
		settle(t, s, cmd)

		assert.Equal(t, step.cursor, s.albums.Cursor(), step.key)
	}
}

// TestKeyDropsHeldAlbum covers a key that moves the cursor while the local files are listed again,
// which puts the cursor where the user wants it rather than back on its album.
func TestKeyDropsHeldAlbum(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.rescan()
	require.True(t, s.albums.Holding())

	_, ok := s.Key(keymap.Down, "")
	require.True(t, ok)

	assert.False(t, s.albums.Holding())
}

// TestKeyOpens covers enter opening the album detail of the album under the cursor, which asks
// for its tracks, and esc closing it. Enter opens nothing while the cursor is on no loaded album
// or there is no source.
func TestKeyOpens(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	cmd, ok := s.Key(keymap.Enter, "")
	require.True(t, ok)
	require.NotNil(t, cmd, "the detail asks for the album's tracks")

	album, open := s.detail.Album()
	require.True(t, open)
	assert.Equal(t, library.BoardAlbums()[library.AlbumsCursor], album)

	_, ok = s.Key(keymap.Esc, "")
	require.True(t, ok)

	_, open = s.detail.Album()
	assert.False(t, open)

	lineupOf(s).list = nil

	cmd, _ = s.Key(keymap.Enter, "")
	assert.Nil(t, cmd, "there is no source")

	empty, _ := newState(t, &library.AlbumsBrowser{}, nil)

	cmd, _ = empty.Key(keymap.Enter, "")
	assert.Nil(t, cmd, "no album has loaded")
}

// TestKeyAdds covers adding the album under the cursor to the queue:
//   - a and A add it through the caller's load, which reports for the active source in the
//     current generation.
//   - a refused add.
//   - nothing while the cursor is on no loaded album or there is no source.
func TestKeyAdds(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{
		Listing: library.BoardAlbums(), Total: library.AlbumsCount, Tracks: library.DetailTracks(),
	}
	s, lineup := newState(t, files, nil)
	settle(t, s, s.load())

	ctrl := viewmocks.NewMockPlayer(t)
	s.rt.Player = ctrl
	items := queue.Of(library.DetailTracks())

	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Twice()
	ctrl.EXPECT().Add(mock.Anything, items).Return(errRefused).Once()

	for _, key := range []string{keymap.Add, keymap.AddAlbum} {
		cmd, ok := s.Key(key, "")
		require.True(t, ok)
		require.NotNil(t, cmd)
		assert.Equal(t, loadedMsg{err: nil, actErr: nil, key: source.LocalKey, gen: lineup.gen}, cmd())
	}

	cmd, _ := s.Key(keymap.AddAlbumShift, "")
	msg, ok := cmd().(loadedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.actErr, errRefused)
	assert.Equal(t, []string{"0", "0", "0"}, files.Refs)

	files.Err = errRefused

	msg, ok = s.add()().(loadedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused, "the tracks did not load")

	s.albums.Point(library.AlbumsCount - 1)
	assert.Nil(t, s.add(), "the last page has not loaded")

	lineupOf(s).list = nil
	assert.Nil(t, s.add())
}

// TestPlayAsk covers the ask of the Play and Shuffle entries of an album's context menu: each plays
// the album under the cursor from its first track through the caller's load, and Shuffle turns
// shuffle on first.
func TestPlayAsk(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{
		Listing: library.BoardAlbums(), Total: library.AlbumsCount, Tracks: library.DetailTracks(),
	}
	s, lineup := newState(t, files, nil)
	settle(t, s, s.load())

	ctrl := viewmocks.NewMockPlayer(t)
	s.rt.Player = ctrl
	items := queue.Of(library.DetailTracks())
	loaded := loadedMsg{err: nil, actErr: nil, key: source.LocalKey, gen: lineup.gen}

	ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Twice()
	ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()

	cmd, ok := s.Update(playMsg{shuffle: false})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, loaded, cmd())

	cmd, ok = s.Update(playMsg{shuffle: true})
	require.True(t, ok)
	assert.Equal(t, loaded, cmd())
}

// TestGridKey covers the keys of the grid and the list:
//   - the view toggle key shows the grid and loads the cards it shows.
//   - the movement keys move between its cards while it shows.
//   - the list leaves the arrows to the TUI, which seeks with them.
//   - the keys neither binds are left to the TUI.
func TestGridKey(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	cmd, ok := s.Key(keymap.ViewToggle, "")
	require.True(t, ok)
	assert.Nil(t, cmd, "the cards in view have loaded")
	assert.True(t, s.grid.On())

	cmd, ok = s.Key("right", "")
	require.True(t, ok)
	settle(t, s, cmd)
	assert.Equal(t, library.AlbumsCursor+1, s.albums.Cursor())

	_, ok = s.Key(keymap.ViewToggle, "")
	require.True(t, ok)

	_, ok = s.Key("right", "")
	assert.False(t, ok, "the list's arrows seek")

	_, ok = s.Key(keymap.Space, "")
	assert.False(t, ok, "space is the TUI's")
}

// TestDetailSourceKeys covers [ and ] asking for another source while the album detail shows,
// which the view's source picker answers.
func TestDetailSourceKeys(t *testing.T) {
	t.Parallel()

	s := openedDetail(t)

	cmd, ok := s.Key(keymap.NextSource, "")
	require.True(t, ok)
	assert.Equal(t, view.ActivateSourceMsg{Key: "", Step: 1}, cmd())

	_, ok = s.Key("x", "x")
	assert.False(t, ok, "a key the detail leaves goes no further")
}

// TestSortBy covers choosing an order:
//   - a new order lists the active source again from the top. It does so in the same generation,
//     which leaves the other views their listings.
//   - the order in use does nothing.
//   - an artist's albums keep an order of their own.
//   - an order the source does not offer lists as the most recently added.
func TestSortBy(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s, lineup := boardState(t)
	lineupOf(s).list = []source.Connection{{Browser: files, Key: source.LocalKey, Name: "Local", Sorts: localSorts()}}

	settle(t, s, s.sortBy(catalog.SortName))

	assert.Equal(t, uint64(1), lineup.gen, "a new order stays in its generation")
	assert.Equal(t, 0, s.albums.Cursor())
	assert.Equal(t, catalog.SortName, s.order.inUse(s.artist))
	require.NotEmpty(t, files.Queries)
	assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortName},
		files.Queries[len(files.Queries)-1])

	assert.Nil(t, s.sortBy(catalog.SortName), "the order in use lists nothing again")

	settle(t, s, s.sortBy(catalog.SortPlays))
	assert.Equal(t, catalog.SortAdded, s.order.inUse(s.artist), "an order the source does not offer lists as recently added")
	assert.Equal(t, uint64(1), lineup.gen)

	s.filter(listedArtist{Ref: "ar-1", Name: "Air"})
	assert.Nil(t, s.sortBy(catalog.SortYear), "an artist's albums list by year already")

	settle(t, s, s.sortBy(catalog.SortArtist))
	assert.Equal(t, catalog.SortArtist, s.ArtistOrder())
	s.order.offer(serverSorts(), nil)
	assert.Equal(t, catalog.SortPlays, s.order.all.InUse(), "the order chosen for every album stays")
}

// TestSortByFlips covers choosing the order in use again, which runs it the other way where the
// source lists it so, and back again. Another order runs its own way first. A source that lists
// the order one way only keeps it as it is.
func TestSortByFlips(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s, lineup := boardState(t)
	lineupOf(s).list = []source.Connection{{
		Browser: files, Key: source.LocalKey, Name: "Local", Sorts: localSorts(), Reversible: localSorts(),
	}}
	s.order.offer(localSorts(), localSorts())

	settle(t, s, s.sortBy(catalog.SortYear))
	assert.False(t, s.order.reversed(s.artist))

	settle(t, s, s.sortBy(catalog.SortYear))
	assert.True(t, s.order.reversed(s.artist), "the order in use runs the other way")
	assert.True(t, files.Queries[len(files.Queries)-1].Reversed)
	assert.Equal(t, uint64(1), lineup.gen)

	settle(t, s, s.sortBy(catalog.SortYear))
	assert.False(t, s.order.reversed(s.artist), "and back")

	settle(t, s, s.sortBy(catalog.SortYear))
	settle(t, s, s.sortBy(catalog.SortName))
	assert.False(t, s.order.reversed(s.artist), "another order runs its own way first")

	lineupOf(s).list[0].Reversible = nil
	s.order.offer(localSorts(), nil)
	assert.Nil(t, s.sortBy(catalog.SortName), "a source that lists the order one way keeps it")
	assert.False(t, s.order.reversed(s.artist))
}

// TestListFavorites covers Favorites only:
//   - it lists the favorites alone in a new generation.
//   - it does nothing while it lists them already.
//   - the column titles show no arrow while it lists, since its order is not that of any column.
//   - an order lists every album again.
func TestListFavorites(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	favs := &library.AlbumsBrowser{Listing: library.BoardAlbums()[:4], Total: 4}
	s, lineup := newState(t, files, favs)

	settle(t, s, s.listFavorites())

	assert.True(t, s.listsFavorites())
	assert.Equal(t, uint64(1), lineup.gen)
	assert.Nil(t, s.listFavorites(), "the favorites list already")

	length, _ := s.albums.Length()
	assert.Equal(t, 4, length)

	s.order.all.Set(catalog.SortYear)
	assert.NotContains(t, listCanvas(t, s, 96, 20).Plain(), "↑", "the favorites list in no column's order")

	settle(t, s, s.sortBy(catalog.SortYear))
	assert.False(t, s.listsFavorites(), "an order lists every album again")
	assert.Contains(t, listCanvas(t, s, 96, 20).Plain(), "Year↑")
}

// TestSortsSide covers the sort side of the Albums view's pickers: the orders the source offers
// and Favorites only below a rule, the entry in use, and the listing each entry chooses. While the
// album detail shows, the sort menu has nothing to offer.
func TestSortsSide(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s, _ := newState(t, files, files)
	side := sorts{state: s}

	assert.Equal(t, []string{"Recently added", "Name", "Artist", "Year", caption.FavoritesOnly}, side.Names())
	assert.Equal(t, 4, side.Rule())
	assert.Equal(t, 0, side.InUse())

	settle(t, s, side.Sort(3))
	assert.Equal(t, catalog.SortYear, s.order.inUse(s.artist))
	assert.Equal(t, 3, side.InUse())

	settle(t, s, side.Sort(4))
	assert.True(t, s.listsFavorites())
	assert.Equal(t, 4, side.InUse())
	assert.Equal(t, caption.FavoritesOnly, s.orderName())

	s.filter(listedArtist{Ref: "ar-1", Name: "Air"})
	assert.Equal(t, 0, side.Rule(), "one artist's albums offer no Favorites only")
	assert.Nil(t, side.Sort(9))

	album := library.BoardAlbums()[0]
	s.detail.Open(&album, "")
	assert.Nil(t, side.Names())
}

// TestKeyLeavesArtist covers esc on an artist's albums asking the TUI to leave the artist, and esc
// on every album leaving the key to the TUI.
func TestKeyLeavesArtist(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	_, ok := s.Key(keymap.Esc, "")
	assert.False(t, ok)

	s.filter(listedArtist{Ref: "ar-1", Name: "Air"})

	cmd, ok := s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.Equal(t, view.CloseArtistMsg{}, cmd())
}
