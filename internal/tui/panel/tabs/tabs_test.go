// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tabs_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// pingMsg is a message only the test's part takes.
type pingMsg struct{}

// stripEntry matches one tab of the compact layout's tab strip, with these groups:
//   - the tab's key.
//   - the tab's name, empty for a tab drawn without one.
var stripEntry = regexp.MustCompile(`(\d+) ?(\S*)`)

// TestMain points the home and XDG directories at a temporary directory, since every rig opens a
// session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// mouseRig returns a rig with the mouse on over two sources, which plays the design state at the
// boards' time.
//
// The local files list through browser, connected and in the local orders. A Subsonic server
// named server 1 holds thirty albums and answers tests. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - browser: the local files' browser.
//
// Returns:
//   - *rig.Rig: the rig.
func mouseRig(t *testing.T, width, height int, browser source.Browser) *rig.Rig {
	t.Helper()

	tested := &accounts.TestedServer{Err: nil, Tests: 0}

	srcs := rig.Over(browser, rig.ListingBrowser("server:1", 30, 30))
	srcs[0].Sorts, srcs[0].Status = index.NewConnection(nil).Sorts, source.StatusConnected
	srcs[1].Searcher, srcs[1].Test, srcs[1].Kind, srcs[1].Label = tested, tested.Test, "subsonic", "Subsonic"
	srcs[1].Status = source.StatusConnected

	time.Sleep(time.Until(library.BoardNow()))

	r := rig.New(t, &rig.Config{Settings: map[string]string{"ui.mouse": "true"}, Options: nil, Sources: srcs})
	r.Size(width, height)
	r.Send(live.StateMsg(designtest.State()))

	return r
}

// TestTabSpecs covers the tabs the compact tab strip shows and the panels their keys open.
//
// The strip shows one named entry per tab in key order. Each key opens a panel titled with its
// name. 0 opens nothing.
func TestTabSpecs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		// The Sources view reads its sources' accounts once it opens.
		admin := accounts.NewSourceAdmin()

		r := rig.New(t, &rig.Config{
			Settings: nil, Options: func(opts *assembly.Options) { opts.Accounts = admin }, Sources: nil,
		})
		r.Size(80, 24)
		r.Send(live.StateMsg(designtest.QueueState()))

		strip := r.Lines()[1]
		entries := stripEntry.FindAllStringSubmatch(strip, -1)
		require.Len(t, entries, len(panelview.AllTabs()), "the strip shows every tab: %q", strip)

		for i, each := range panelview.AllTabs() {
			assert.Equal(t, each.Key(), entries[i][1], "the strip follows the tabs' numbers")
			assert.NotEmpty(t, entries[i][2], "tab %s has a name", entries[i][1])
		}

		assert.NotContains(t, strip, " 0 ", "no tab has the number 0")

		before := r.Lines()
		r.Press("0")
		assert.Equal(t, before, r.Lines(), "0 opens no tab")

		for _, entry := range entries {
			r.Press(entry[1])
			assert.Contains(t, r.Frame(), "╭─ "+entry[2], "tab %s has its part", entry[1])
		}
	})
}

// TestTracksInModel covers the keys of the Tracks view.
//
// 3 opens the view on the active source's first page. The end key pages to the last track, and
// enter plays it. The playback keys keep their meaning there. ] lists the next source from the top.
func TestTracksInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const total = 150

		files := &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 3, 3), Err: nil,
			Listing: library.TrackListing(source.LocalKey, total), Queries: nil, Total: total,
		}
		server := &library.TracksBrowser{
			Browser: rig.ListingBrowser("server:1", 3, 3), Err: nil, Listing: library.TrackListing("server:1", 5),
			Queries: nil, Total: 5,
		}

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(files, server)})
		r.Size(80, 24)

		r.Press("3")
		require.Contains(t, r.Frame(), "╭─ Tracks")
		assert.Equal(t, []int{0, 100}, files.Offsets(), "the first page, then the rest in the background")
		assert.Contains(t, r.Frame(), "╭─ Tracks 150")

		r.Press("G")
		assert.Equal(t, []string{files.Listing[total-1].Title}, r.CursorTexts("Tracks"))
		assert.Equal(t, []int{0, catalog.DefaultPageSize}, files.Offsets(), "the end key loads the last page")

		last := queue.ItemOf(files.Listing[total-1])

		r.Ctrl.EXPECT().Play(mock.Anything, []queue.Item{last}, 0).Return(nil).Once()
		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()

		r.Press("enter", "space")

		r.Press("]")

		assert.Contains(t, r.Frame(), "server 1 ▾")
		assert.Equal(t, []string{server.Listing[0].Title}, r.CursorTexts("Tracks"),
			"the next source lists from the top")
		assert.Equal(t, []int{0}, server.Offsets())
		assert.Contains(t, r.Frame(), "╭─ Tracks 5")
	})
}

// TestTracksAddAlbum covers A in the Tracks view, which adds the album of the track under the cursor.
//
// A does the same on a track in the Artists view. The album loads from the listed source with each
// item's place on the album. The load sets the source's status. A track that names no album adds
// nothing.
func TestTracksAddAlbum(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		albums := rig.ListingBrowser(source.LocalKey, 3, 3)
		albums.Tracks = library.TrackListing(source.LocalKey, 2)
		albums.Tracks[0].Number, albums.Tracks[1].Number = 1, 2

		files := &library.TracksBrowser{
			Browser: albums, Err: nil, Listing: library.TrackListing(source.LocalKey, 3), Queries: nil, Total: 3,
		}
		files.Listing[1].AlbumRef = "al-1"

		// The server only takes the active source's place, so the sidebar shows the local files'
		// status in its own color.
		server := &library.TracksBrowser{
			Browser: rig.ListingBrowser("server:1", 0, 0), Err: nil, Listing: nil, Queries: nil, Total: 0,
		}

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(files, server)})
		r.Size(80, 24)

		r.Press("3")
		require.Contains(t, r.Frame(), "╭─ Tracks")

		assert.Nil(t, r.Update(r.Key("A")), "the first track names no album")

		want := queue.Of(albums.Tracks)
		require.Equal(t, 2, want[1].TrackCount)

		r.Ctrl.EXPECT().Add(mock.Anything, want).Return(nil).Once()

		r.Press("j", "A")

		assert.Equal(t, []string{"al-1"}, albums.Refs)

		loaded, counted := len(files.Queries), len(albums.Queries)

		r.Press("]")
		r.Size(layout.FullMinWidth, 36)
		require.Len(t, files.Queries, loaded, "nothing lists the local files' tracks again")
		require.Len(t, albums.Queries, counted, "nothing lists the local files' albums again")

		_, row := r.Cell("● Local")
		connected := designtest.StyleCode(t, designtest.Palette(t).Style(theme.Success, theme.Surface, false))
		assert.Equal(t, connected, designtest.StyleAt(t, r.Rows()[row], "●"))
	})
}

// TestTrackRowZones covers the mouse on the rows of the Tracks view.
//
// A click selects a track, and the wheel leaves the cursor on it, here at the list's top where
// there is nothing above to scroll to. A double-click plays from the track.
func TestTrackRowZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tracks := library.BoardTracks()
		r := mouseRig(t, 120, 36, &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: tracks, Queries: nil,
			Total: library.TracksTotal,
		})

		r.ClickText("♪ Tracks")
		r.ClickText("Reckoner")
		assert.Equal(t, []string{tracks[4].Title}, r.CursorTexts("Tracks"))

		col, row := r.Cell("Reckoner")
		r.Wheel(col, row, tea.MouseWheelUp)
		assert.Equal(t, []string{tracks[4].Title}, r.CursorTexts("Tracks"))

		r.Ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
			return len(items) > 0 && items[0].Title == "Glory Box"
		}), 0).Return(nil).Once()

		col, row = r.Cell("Glory Box")
		r.DoubleClick(col, row)
	})
}

// TestFavoritesOnlyTracks covers the Tracks view's sort menu, which lists its one order and
// Favorites only.
//
// Favorites only lists the source's favorite tracks alone. The order lists every track again.
func TestFavoritesOnlyTracks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, db.Close()) })

		favs := favorites.NewLibrary(db, queuetest.Empty, playliststest.FavoriteChecker{Gone: nil, Missing: nil})

		files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
		files.Listing = library.BoardAlbums()

		r := rig.New(t, &rig.Config{
			Settings: nil,
			Options:  func(opts *assembly.Options) { opts.Favorites = favs },
			Sources: []source.Connection{{
				Browser:  files,
				Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)},
				Key:      source.LocalKey, Name: "Local", Kind: source.LocalKey, Status: source.StatusConnected,
				InSearch: true,
			}},
		})
		r.Size(120, 36)

		item := queue.ItemOf(library.LocalTrack("Angel"))

		fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &item})
		require.NoError(t, err)

		_, err = favs.Toggle(t.Context(), []favorites.Favorite{fav})
		require.NoError(t, err)

		r.Send(ask.ChangedMsg{Kind: changes.KindFavorites})

		r.Press("3")
		r.Press(keymap.SortMenu)
		require.Contains(t, r.Frame(), "│ "+caption.FavoritesOnly+" │", "the sort menu shows")

		r.Press(keymap.Down, keymap.Enter)

		_, top := r.Cell("╭─ Tracks")
		assert.Contains(t, r.Frame(), "Angel")
		assert.Contains(t, r.Lines()[top], "sort "+caption.FavoritesOnly+" ▾")

		r.Press(keymap.SortMenu, keymap.Up, keymap.Enter)
		assert.NotContains(t, r.Lines()[top], "sort "+caption.FavoritesOnly+" ▾")
	})
}

// TestArtistsAlbumOrder covers the Artists view listing an artist's albums in the order the Albums
// tab uses for one artist's albums.
//
// The order holds only as far as the active source offers it. The local files keep no play
// counts, so most played lists as the most recently added.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := library.ArtistsBoard()
		srcs := rig.Over(files)
		srcs[0].Sorts = index.NewConnection(nil).Sorts

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: srcs})
		r.Size(layout.FullMinWidth, 36)

		// artistOrder chooses the order of one artist's albums on the Albums tab.
		//
		// It opens the artist's albums and moves the sort menu's cursor by keys from the order in
		// use.
		artistOrder := func(label string, keys ...string) {
			r.Send(panelview.OpenArtistMsg{Artist: catalog.Artist{
				Source: source.LocalKey, Ref: "ar-1", Name: "ar-1", Albums: 0,
			}})
			r.Press(keymap.SortMenu)
			r.Press(keys...)
			r.Press(keymap.Enter)

			_, top := r.Cell("╭─ Albums")
			require.Contains(t, r.Lines()[top], "sort "+label+" ▾")
		}

		// listed returns the last album query the Artists view makes once 1 opens it and the
		// cursor moves to the second artist.
		listed := func() catalog.AlbumQuery {
			asked := len(files.AlbumQueries)

			r.Press("1", keymap.Down)
			require.Greater(t, len(files.AlbumQueries), asked, "the Artists view lists the artist's albums")

			return files.AlbumQueries[len(files.AlbumQueries)-1]
		}

		artistOrder("Name", keymap.Up, keymap.Up)
		r.Press(keymap.Esc)
		assert.Equal(t, catalog.AlbumQuery{
			Artist: "artist-1", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortName,
		}, listed())

		// The local files offer most played while the order is chosen, and not once the artist's
		// albums are left.
		played := srcs[0]
		played.Sorts = append(index.NewConnection(nil).Sorts, catalog.SortPlays)
		r.Put(&played)
		artistOrder("Most played", slices.Repeat([]string{keymap.Down}, 6)...)
		r.Put(&srcs[0])
		r.Press(keymap.Esc)

		// A new order starts a new generation, which lists the artists again.
		assert.Equal(t, catalog.AlbumQuery{
			Artist: "artist-1", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortAdded,
		}, listed(), "the local files keep no play counts")
	})
}

// TestArtistsInModel covers the Artists view in the model:
//   - 1 opens it on the active source's artists.
//   - the arrows move between its columns rather than seek.
//   - enter on a track plays its album from it.
//   - ], ctrl+r and a source menu choice list the new generation from the top.
func TestArtistsInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		// listing is the queries of a whole listing of the board's 336 artists: the first page, then
		// the rest in the background.
		listing := []catalog.ArtistQuery{
			{Offset: 0, Limit: catalog.DefaultPageSize},
			{Offset: 100, Limit: catalog.DefaultPageSize},
			{Offset: 200, Limit: catalog.DefaultPageSize},
			{Offset: 300, Limit: catalog.DefaultPageSize},
		}

		files, server := library.ArtistsBoard(), library.ArtistsBoard()

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(files, server)})
		r.Size(layout.FullMinWidth, 36)

		r.Press("1")
		require.Contains(t, r.Frame(), "╭─ Artists")

		assert.Equal(t, listing, files.ArtistQueries, "the view holds every artist")
		assert.Contains(t, r.Frame(), "╭─ Artists 336")

		// The mock expects no seek, so an arrow that seeks fails the test.
		r.Press("left")

		for range library.ArtistsArtistRow {
			r.Press("down")
		}

		assert.Contains(t, r.Lines()[0], "gofi › "+artists.Tab().Title+" › Massive Attack")

		r.Press("right", "j", "j", "right")
		require.Equal(t, []string{library.MezzanineTracks()[0].Title}, r.CursorTexts("Artists"),
			"the focus is on the tracks")

		r.Ctrl.EXPECT().Play(mock.Anything, queue.Of(library.MezzanineTracks()), 1).Return(nil).Once()

		r.Press("j", "enter")

		// steps lists each source key with the source the view lists after it and its browser.
		steps := []struct {
			browser *library.ArtistsBrowser
			keys    []string
			name    string
		}{
			{keys: []string{"]"}, name: "server 1", browser: server},
			{keys: []string{"ctrl+r"}, name: "server 1", browser: server},
			{keys: []string{"ctrl+s", "k", "enter"}, name: "Local", browser: files},
		}

		for _, step := range steps {
			asked := len(step.browser.ArtistQueries)

			r.Press(step.keys...)

			assert.Equal(t, listing, step.browser.ArtistQueries[asked:],
				"the key starts a new generation, which the view lists from its first page")
			assert.Contains(t, r.Frame(), "source "+step.name+" ▾")
			assert.Equal(t, []string{designtest.BoardAir}, r.CursorTexts("Artists"),
				"the view starts from the top")
		}
	})
}

// TestArtistsRowZones covers the columns of the Artists view:
//   - a click on an artist selects it and lists its albums.
//   - a click on an album moves the focus there and lists its tracks.
//   - the wheel moves the cursor of the column under it.
//   - a double-click on a track plays the album from it.
func TestArtistsRowZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		board := library.ArtistsBoard()
		r := mouseRig(t, 120, 36, board)

		r.ClickText("♫ Artists")
		r.ClickText("Massive Attack")
		assert.Equal(t, []string{board.ArtistList[library.ArtistsArtistRow].Name}, r.CursorTexts("Artists"))

		r.ClickText("Mezzanine")
		assert.Equal(t, []string{"Mezzanine"}, r.CursorTexts("Artists"))

		col, row := r.Cell("Air")
		r.Wheel(col, row, tea.MouseWheelDown)
		assert.Equal(t, []string{board.ArtistList[library.ArtistsArtistRow+1].Name}, r.CursorTexts("Artists"),
			"the wheel moves the focus to its column")

		col, row = r.Cell("Massive Attack")
		r.ClickAlone(col, row)
		r.ClickText("Mezzanine")

		r.Ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]queue.Item"), 2).Return(nil).Once()

		col, row = r.Cell("Teardrop")
		r.DoubleClick(col, row)
		assert.Equal(t, []string{"Teardrop"}, r.CursorTexts("Artists"))
	})
}

// TestParts covers the tabs' parts. A tab's view is its part. A resize fits each part to the main
// panel. A message goes to the parts in turn until one takes it, and none takes one that is no
// part's.
func TestParts(t *testing.T) {
	t.Parallel()

	part := viewmocks.NewMockView(t)
	radio := panelview.Tab{
		Title: "Radio", Icon: "", Find: catalog.KindAll,
		Count: 0, Number: panelview.TabRadio, Finds: false, Browses: false,
	}
	all := tabs.New(&tabs.Deps{
		Covers: nil, Entries: []tabs.Entry{{View: part, Tab: radio}}, Open: panelview.TabAlbums,
	})
	area := layout.Rect{Col: 24, Row: 2, Width: 96, Height: 29}

	assert.Equal(t, part, all.Spec(panelview.TabRadio).View)

	part.EXPECT().Resize(area).Return(nil).Once()
	assert.Nil(t, all.ResizeParts(area))

	part.EXPECT().Update(pingMsg{}).Return(nil, true).Once()
	part.EXPECT().Update(mock.Anything).Return(nil, false).Once()

	_, took := all.PartsMsg(pingMsg{})
	assert.True(t, took)

	_, took = all.PartsMsg(tea.KeyPressMsg{})
	assert.False(t, took)
}
