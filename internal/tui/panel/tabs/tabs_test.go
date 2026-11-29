// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tabs_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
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

// everyFavorite is a check that finds every favorite available, so the tests do not depend on
// the disk.
type everyFavorite struct{}

// pingMsg is a message only the test's part takes.
type pingMsg struct{}

// Every favorite of the tests can play.
var _ favorites.Checker = everyFavorite{}

// Mouse test timing.
const (
	// clickApart is how long a test waits before a click, so two clicks never pair by chance.
	clickApart = time.Second
	// clickQuick is the time between the two clicks of a double-click in the tests.
	clickQuick = 100 * time.Millisecond
)

// stripEntry matches one tab of the compact layout's tab strip, with these groups:
//   - the tab's key.
//   - the tab's name, empty for a tab drawn without one.
var stripEntry = regexp.MustCompile(`(\d+) ?(\S*)`)

// Check marks every favorite available.
//
// Parameters:
//   - _: unused.
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: nil.
func (everyFavorite) Check(_ context.Context, favs []favorites.Favorite) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(favs))
	for range favs {
		found = append(found, availability.Available)
	}

	return found, nil
}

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
	srcs[0].Sorts, srcs[0].Status = index.AlbumSorts(), source.StatusConnected
	srcs[1].Searcher, srcs[1].Test, srcs[1].Kind, srcs[1].Label = tested, tested.Test, "subsonic", "Subsonic"
	srcs[1].Status = source.StatusConnected

	time.Sleep(time.Until(library.BoardNow()))

	r := rig.New(t, &rig.Config{Settings: map[string]string{"ui.mouse": "true"}, Options: nil, Sources: srcs})
	r.Size(width, height)
	r.Send(live.StateMsg(designtest.State()))

	return r
}

// click presses and releases the left button at a cell, a second after the last click.
//
// Parameters:
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
func click(r *rig.Rig, col, row int) {
	time.Sleep(clickApart)
	r.Click(col, row)
}

// clickText clicks the first cell of the first place text shows, a second after the last click.
//
// Parameters:
//   - r: the rig.
//   - text: the text.
func clickText(r *rig.Rig, text string) {
	col, row := r.Cell(text)
	click(r, col, row)
}

// doubleClick clicks a cell twice, 100 ms apart.
//
// Parameters:
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
func doubleClick(r *rig.Rig, col, row int) {
	click(r, col, row)
	time.Sleep(clickQuick)
	r.Click(col, row)
}

// wheel turns the wheel a step over a cell, up or down.
//
// Parameters:
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
//   - button: the wheel's direction.
func wheel(r *rig.Rig, col, row int, button tea.MouseButton) {
	r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: button, Mod: 0})
}

// frame returns the frame the rig shows as plain text.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - string: the frame.
func frame(r *rig.Rig) string {
	return r.Frame()
}

// cursorText returns the texts the main panel draws in the bold selection.
//
// The bold selection marks the primary cell of the cursor row in the list or column in focus. The
// main panel is what shows below and right of the corner of the border that opens with panel's
// title.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - panel: the start of the main panel's title, such as Tracks.
//
// Returns:
//   - []string: the texts, trimmed, top down and left to right.
func cursorText(t *testing.T, r *rig.Rig, panel string) []string {
	t.Helper()

	from, top := r.Cell("╭─ " + panel)
	selected := designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, true))

	var texts []string

	for _, rest := range r.Rows()[top+1:] {
		active, col, run := "", 0, ""

		for rest != "" {
			if strings.HasPrefix(rest, "\x1b[") {
				end := strings.IndexByte(rest, 'm')
				require.GreaterOrEqual(t, end, 0, "an escape sequence on the row ends")

				active, rest = rest[:end+1], rest[end+1:]

				continue
			}

			cluster, width := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)

			if active == selected && col >= from {
				run += cluster
			} else if text := strings.TrimSpace(run); text != "" {
				texts, run = append(texts, text), ""
			} else {
				run = ""
			}

			col, rest = col+width, rest[len(cluster):]
		}

		if text := strings.TrimSpace(run); text != "" {
			texts = append(texts, text)
		}
	}

	return texts
}

// localTrack returns a local track of the tests, whose ref is its title's path.
//
// Parameters:
//   - title: the track's title.
//
// Returns:
//   - catalog.Track: the track.
func localTrack(title string) catalog.Track {
	return catalog.Track{
		Source: source.LocalKey, Ref: "/music/" + title + ".flac", Title: title, Artist: "Massive Attack",
		Album: "Mezzanine", AlbumRef: "Massive Attack\x1fMezzanine", Duration: designtest.MinSec(5, 0),
	}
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
		r.Size(layout.CompactMinWidth, layout.CompactMinHeight)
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
			assert.Contains(t, frame(r), "╭─ "+entry[2], "tab %s has its part", entry[1])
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
		r.Size(layout.CompactMinWidth, layout.CompactMinHeight)

		r.Press("3")
		require.Contains(t, frame(r), "╭─ Tracks")
		assert.Equal(t, []int{0}, files.Offsets())
		assert.Contains(t, frame(r), "╭─ Tracks 150")

		r.Press("G")
		assert.Equal(t, []string{files.Listing[total-1].Title}, cursorText(t, r, "Tracks"))
		assert.Equal(t, []int{0, catalog.DefaultPageSize}, files.Offsets(), "the end key loads the last page")

		last := queue.ItemOf(files.Listing[total-1])

		r.Ctrl.EXPECT().Play(mock.Anything, []queue.Item{last}, 0).Return(nil).Once()
		r.Ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()

		r.Press("enter", "space")

		r.Press("]")

		assert.Contains(t, frame(r), "server 1 ▾")
		assert.Equal(t, []string{server.Listing[0].Title}, cursorText(t, r, "Tracks"),
			"the next source lists from the top")
		assert.Equal(t, []int{0}, server.Offsets())
		assert.Contains(t, frame(r), "╭─ Tracks 5")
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
		r.Size(layout.CompactMinWidth, layout.CompactMinHeight)

		r.Press("3")
		require.Contains(t, frame(r), "╭─ Tracks")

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
// A click selects a track, and the wheel moves the cursor. A double-click plays from the track.
func TestTrackRowZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tracks := library.BoardTracks()
		r := mouseRig(t, 120, 36, &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: tracks, Queries: nil,
			Total: library.TracksTotal,
		})

		clickText(r, "♪ Tracks")
		clickText(r, "Reckoner")
		assert.Equal(t, []string{tracks[4].Title}, cursorText(t, r, "Tracks"))

		col, row := r.Cell("Reckoner")
		wheel(r, col, row, tea.MouseWheelUp)
		assert.Equal(t, []string{tracks[3].Title}, cursorText(t, r, "Tracks"))

		r.Ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
			return len(items) > 0 && items[0].Title == "Glory Box"
		}), 0).Return(nil).Once()

		col, row = r.Cell("Glory Box")
		doubleClick(r, col, row)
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

		favs := favorites.NewLibrary(db, queuetest.Empty)
		favs.UseChecker(everyFavorite{})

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

		item := queue.ItemOf(localTrack("Angel"))

		fav, err := favorites.FromItem(&item, favorites.KindTrack)
		require.NoError(t, err)

		_, err = favs.Add(t.Context(), &fav)
		require.NoError(t, err)

		r.Send(ask.ChangedMsg{Kind: changes.KindFavorites})

		r.Press("3")
		r.Press(keymap.SortMenu)
		require.Contains(t, frame(r), "│ "+caption.FavoritesOnly+" │", "the sort menu shows")

		r.Press(keymap.Down, keymap.Enter)

		_, top := r.Cell("╭─ Tracks")
		assert.Contains(t, frame(r), "Angel")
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
		srcs[0].Sorts = index.AlbumSorts()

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
		played.Sorts = append(index.AlbumSorts(), catalog.SortPlays)
		r.Put(&played)
		artistOrder("Most played", keymap.Down, keymap.Down, keymap.Down)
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
		// firstPage is the one page of artists a listing from the top asks for.
		firstPage := []catalog.ListQuery{{Offset: 0, Limit: catalog.DefaultPageSize}}

		files, server := library.ArtistsBoard(), library.ArtistsBoard()

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(files, server)})
		r.Size(layout.FullMinWidth, 36)

		r.Press("1")
		require.Contains(t, frame(r), "╭─ Artists")

		assert.Equal(t, firstPage, files.ArtistQueries, "the view holds the first page of artists")
		assert.Contains(t, frame(r), "╭─ Artists 336")

		// The mock expects no seek, so an arrow that seeks fails the test.
		r.Press("left")

		for range library.ArtistsArtistRow {
			r.Press("down")
		}

		assert.Contains(t, r.Lines()[0], "gofi › "+artists.Tab().Title+" › Massive Attack")

		r.Press("right", "j", "j", "right")
		require.Equal(t, []string{library.MezzanineTracks()[0].Title}, cursorText(t, r, "Artists"),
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

			assert.Equal(t, firstPage, step.browser.ArtistQueries[asked:],
				"the key starts a new generation, which the view lists from its first page")
			assert.Contains(t, frame(r), "source "+step.name+" ▾")
			assert.Equal(t, []string{designtest.BoardAir}, cursorText(t, r, "Artists"),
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

		clickText(r, "♫ Artists")
		clickText(r, "Massive Attack")
		assert.Equal(t, []string{board.ArtistList[library.ArtistsArtistRow].Name}, cursorText(t, r, "Artists"))

		clickText(r, "Mezzanine")
		assert.Equal(t, []string{"Mezzanine"}, cursorText(t, r, "Artists"))

		col, row := r.Cell("Air")
		wheel(r, col, row, tea.MouseWheelDown)
		assert.Equal(t, []string{board.ArtistList[library.ArtistsArtistRow+1].Name}, cursorText(t, r, "Artists"),
			"the wheel moves the focus to its column")

		col, row = r.Cell("Massive Attack")
		click(r, col, row)
		clickText(r, "Mezzanine")

		r.Ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]queue.Item"), 2).Return(nil).Once()

		col, row = r.Cell("Teardrop")
		doubleClick(r, col, row)
		assert.Equal(t, []string{"Teardrop"}, cursorText(t, r, "Artists"))
	})
}

// TestParts covers the tabs' parts. A tab's view is its part. A resize fits each part to the main
// panel. A message goes to the parts in turn until one takes it, and none takes one that is no
// part's.
func TestParts(t *testing.T) {
	t.Parallel()

	part := viewmocks.NewMockView(t)
	radio := panelview.Tab{
		Title: "Radio", Icon: "", Help: keymap.Group{Title: "", Entries: nil}, Find: catalog.KindAll,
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
