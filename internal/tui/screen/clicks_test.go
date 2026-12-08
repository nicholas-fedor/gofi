// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	gofilibrary "github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// ground returns the style of the first cell of the header, which shows the theme's ground.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the cell's escape sequence.
func ground(t *testing.T, r *rig.Rig) string {
	t.Helper()

	return designtest.CellStyle(t, r.Rows()[0], 0)
}

// addMenuShows reports whether the frame shows the add source menu, by its entry for Subsonic
// servers.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether the menu shows.
func addMenuShows(r *rig.Rig) bool {
	return strings.Contains(r.Frame(), "│ Navidrome / Subsonic")
}

// TestTabZoneLeavesCovers covers a click on a view of the sidebar from the views that cover the
// open view.
//
// The Search view stops, and the Now playing view closes. The Settings view closes, putting back
// the theme it previewed, which the ground of the frame shows.
func TestTabZoneLeavesCovers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)

		r.clickText(t, "Search artists", 0)
		require.Equal(t, "Search", crumb(r.Rig))
		r.clickText(t, "≡ Queue", 0)
		assert.Equal(t, "Queue", crumb(r.Rig), "the search stops")

		r.clickText(t, "Dissolved Girl", 36-nowPlayingRows)
		require.Equal(t, "Now playing", crumb(r.Rig))
		r.clickText(t, "♫ Artists", 0)
		assert.Equal(t, "Artists", crumb(r.Rig), "the Now playing view closes")

		r.clickText(t, "⚙ Settings", 0)
		require.True(t, strings.HasPrefix(crumb(r.Rig), "Settings"))

		kept := ground(t, r.Rig)
		col, row := r.cellOf(t, "gofi Light", 0)

		r.ClickAlone(col, row)

		previewed := ground(t, r.Rig)
		require.NotEqual(t, kept, previewed, "the click previews")

		r.clickText(t, "◉ Albums", 0)
		assert.Equal(t, "Albums", crumb(r.Rig), "the Settings view closes")
		assert.Equal(t, kept, ground(t, r.Rig), "and puts back the kept theme")
	})
}

// TestTabZoneClosesDetail covers a click on the open view's own row, which goes back to the
// album list from the album detail, as the view's key does.
func TestTabZoneClosesDetail(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		col, row := r.cellOf(t, "Dummy", 0)

		r.DoubleClick(col, row)
		require.Equal(t, "Albums › Dummy", crumb(r.Rig))

		r.clickText(t, "◉ Albums", 0)
		assert.Equal(t, "Albums", crumb(r.Rig))
	})
}

// TestStripTabZone covers a click on a tab of the compact layout's tab strip, which opens its view
// from wherever the main panel shows, as the view's number key does. The search stops first.
func TestStripTabZone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 80, 24)

		r.clickText(t, "Tracks", 0)
		assert.Equal(t, "Tracks", crumb(r.Rig), "the strip's tab opens its view")

		r.Press("/")
		require.Equal(t, "Search", crumb(r.Rig))
		r.clickText(t, "Queue", 0)
		assert.Equal(t, "Queue", crumb(r.Rig), "the search stops")
	})
}

// TestSettingsZone covers the sidebar's Settings row.
//
// It opens the Settings view in place of the search or the Now playing view, closing them. A second
// click closes it.
func TestSettingsZone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)

		r.clickText(t, "Search artists", 0)
		r.clickText(t, "⚙ Settings", 0)
		require.True(t, strings.HasPrefix(crumb(r.Rig), "Settings"), "the Settings view shows in the search's place")

		r.clickText(t, "⚙ Settings", 0)
		assert.Equal(t, "Albums", crumb(r.Rig))

		r.clickText(t, "Dissolved Girl", 0)
		require.Equal(t, "Now playing", crumb(r.Rig))
		r.clickText(t, "⚙ Settings", 0)
		assert.True(t, strings.HasPrefix(crumb(r.Rig), "Settings"), "the Settings view shows in the Now playing view's place")
	})
}

// TestSettingsCrumb covers a click on the breadcrumb's Settings, which goes back from a section's
// rows to the section list, as esc does there. On the list it does nothing, so it never closes the
// Settings view.
func TestSettingsCrumb(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)

		r.clickText(t, "⚙ Settings", 0)
		require.True(t, strings.HasPrefix(crumb(r.Rig), "Settings"))

		r.clickText(t, "Settings", 0)
		r.clickText(t, "Settings", 0)
		assert.True(t, strings.HasPrefix(crumb(r.Rig), "Settings"), "the Settings view stays")
	})
}

// TestSearchBoxZone covers clicks on the search box and on its scope.
//
// A click on the box opens the Search view in place of the Now playing view. While the results
// have the focus, a click moves the focus back to the input. A click on the open box's scope
// searches the next scope.
//
// The local files find the search boards' results, so down moves the focus from the box to them.
func TestSearchBoxZone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		local := r.sources()[0]
		local.Searcher = &library.Searcher{Reply: library.AnswerWith(0, library.SearchResults(), nil)}
		r.Put(&local)

		r.clickText(t, "Dissolved Girl", 0)
		r.clickText(t, "Search artists", 0)
		require.Equal(t, "Search", crumb(r.Rig), "the Search view shows in the Now playing view's place")

		r.Press("a", "down")
		require.False(t, searchTyping(t, r.Rig), "the results have the focus")

		r.clickText(t, "/", 0)
		assert.True(t, searchTyping(t, r.Rig))

		r.clickText(t, "all sources", 0)
		assert.Contains(t, r.Lines()[0], local.Name+" ▾", "the scope moves to the first source")
	})
}

// TestSourceZones covers the sources of the sidebar.
//
// A click on a source makes it active and lists it. A click on the active one changes nothing and
// lists nothing again. Add source asks to add one.
func TestSourceZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		before := len(r.local.Queries)

		r.clickText(t, "● Local", 0)
		assert.Len(t, r.local.Queries, before, "the active source stays")

		r.clickText(t, "server 1", 0)
		assert.Contains(t, r.Frame(), "▎ ● server 1")
		assert.Contains(t, r.Lines()[fullTop], "source server 1 ▾")
		assert.NotEmpty(t, r.server.Queries, "the source is listed")

		r.clickText(t, "Add source", 0)
		assert.Equal(t, "Sources", crumb(r.Rig), "the sidebar's Add source row opens the Sources view")
		assert.True(t, addMenuShows(r.Rig), "with its add source menu")
	})
}

// TestHelpZoneCompact covers the help hint of the compact layout, which opens the overlay, and
// the overlay closing on a click over the player below it.
func TestHelpZoneCompact(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 80, 24)

		r.clickText(t, "help", 0)
		require.True(t, helpShows(r.Rig))

		r.ClickAlone(40, 21)
		assert.False(t, helpShows(r.Rig))
		assert.Equal(t, tea.MouseModeCellMotion, r.Screen().View().MouseMode)
	})
}

// TestPlaylistsSidebarClicks covers a click on a source row.
//
// YouTube, which lists playlists alone, opens the Playlists view on it from the Albums tab. A
// server lists its playlists while the Playlists view shows. The local files, which keep none, open
// the Albums tab. A row with no source changes nothing.
//
// Which source the Playlists view lists shows in the playlists each source is asked for after the
// click.
func TestPlaylistsSidebarClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		lister := func() *playlists.PlaylistLister {
			return &playlists.PlaylistLister{
				Err: nil, ByRef: nil, Listing: playlists.YouTubePlaylistRows()[:3],
				Tracks: playlists.LikedTracks()[:20], Favs: nil, Pages: nil, Asked: nil,
				Plays: gofilibrary.Plays{},
			}
		}
		server, youtube := lister(), lister()

		files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
		files.Listing = library.BoardAlbums()

		srcs := rig.Over(files, rig.ListingBrowser("subsonic:1", 0, 0), rig.ListingBrowser(accountstest.YouTubeKey, 0, 0))
		srcs[0].Status = source.StatusConnected
		srcs[1].Key, srcs[1].Name, srcs[1].Kind, srcs[1].Label = "subsonic:1", "Navidrome", "subsonic", "Subsonic"
		srcs[1].Lists, srcs[1].Status = server, source.StatusConnected
		srcs[2].Key, srcs[2].Name, srcs[2].Kind, srcs[2].Label = accountstest.YouTubeKey, "YouTube", accounts.KindYouTube, "YouTube"
		srcs[2].Lists, srcs[2].Sorts, srcs[2].PlaylistsOnly = youtube, []catalog.AlbumSort{catalog.SortAdded}, true

		r := rig.New(t, &rig.Config{Settings: map[string]string{settings.MouseKey: "true"}, Options: nil, Sources: srcs})
		r.Size(120, 36)

		_, local := r.Cell("● Local")
		col, _ := r.Cell("YouTube")
		row := local + 2
		require.Empty(t, youtube.Pages, "nothing lists YouTube's playlists before the click")

		r.Click(col, row)
		assert.Equal(t, "Playlists", crumb(r))
		assert.NotEmpty(t, youtube.Pages, "the view lists YouTube's playlists")

		listed := len(server.Pages)
		r.Click(col, row-1)
		assert.Equal(t, "Playlists", crumb(r))
		assert.Greater(t, len(server.Pages), listed, "the view lists the server's playlists")

		r.Click(col, local)
		assert.Equal(t, "Albums", crumb(r))

		before := r.Lines()
		r.Click(col, row+3)
		assert.Equal(t, before, r.Lines(), "no source sits there")
	})
}

// TestSortMenuZones covers the wheel and clicks over the Albums sort menu's entries.
//
// The wheel over the menu moves its cursor. A click on an order lists the albums in it and closes
// the menu.
func TestSortMenuZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		r.clickText(t, "Recently added", 0)
		require.True(t, menuShows(r.Rig))

		col, row := r.cellOf(t, "│ Year", 2)
		r.Wheel(col+2, row, tea.MouseWheelDown)
		require.True(t, menuShows(r.Rig), "the wheel leaves the menu open")

		r.ClickAlone(col+2, row)
		assert.False(t, menuShows(r.Rig))
		assert.Equal(t, catalog.SortYear, r.local.Queries[len(r.local.Queries)-1].Sort)
	})
}

// TestToastZones covers clicks over the toasts.
//
// A click dismisses the toast under it and leaves the others. A click where the stack has no
// toast changes nothing.
//
// The test shows two failures as toasts, which stay until a click dismisses them. A click on the
// header, where no toast shows, leaves them.
func TestToastZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newMouseRig(t, 120, 36)
		r.Send(ask.ToastMsg{Err: nil, Title: "First", Body: "the first body", Kind: ask.Error})
		r.Send(ask.ToastMsg{Err: nil, Title: "Second", Body: "the second body", Kind: ask.Error})
		second := rig.Toast{Title: "Second", Body: "the second body"}
		require.Equal(t, []rig.Toast{{Title: "First", Body: "the first body"}, second}, r.Toasts())

		r.clickText(t, "the first body", 0)
		assert.Equal(t, []rig.Toast{second}, r.Toasts())

		r.ClickAlone(0, 0)
		assert.Equal(t, []rig.Toast{second}, r.Toasts())

		r.clickText(t, "the second body", 0)
		assert.Empty(t, r.Toasts())
	})
}
