// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"regexp"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Keys of the servers the search boards ask, as the boards name them.
const (
	// jellyfinKey is the key of the Jellyfin server.
	jellyfinKey = accountstest.JellyfinKey
	// navidromeKey is the key of the Navidrome server.
	navidromeKey = library.SearchNavidromeKey
)

// menuEntry finds the source menu's entry for server 2.
//
// The menu draws the entry's status mark one cell inside its border. The sidebar draws its entries
// two cells in, so only the open menu matches.
var menuEntry = regexp.MustCompile(`│ \S server 2`)

// TestFullViews covers the keys 1 to 7 opening each view in the full layout: the main panel and
// the breadcrumb name it, and the sidebar selects it. Key 6 selects the SOURCES header, and key 7
// the Playlists row after Tracks.
func TestFullViews(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullModel(t)

		// tests lists a key with the view it opens and the sidebar row it selects.
		tests := []struct {
			key      string
			title    string
			selected int
		}{
			{key: "1", title: "Artists", selected: 2},
			{key: "3", title: "Tracks", selected: 4},
			{key: "4", title: "Playlists", selected: 5},
			{key: "5", title: "Queue", selected: 6},
			{key: "6", title: "Radio", selected: 7},
			{key: "7", title: "Sources", selected: 9},
			{key: "2", title: "Albums", selected: 3},
		}

		for _, tt := range tests {
			r.Update(r.Key(tt.key))

			rows := r.Lines()

			assert.Contains(t, rows[0], "gofi › "+tt.title, "key %s", tt.key)
			assert.Contains(t, rows[fullTop], "╮╭─ "+tt.title+" ", "key %s", tt.key)

			for row := fullTop + 1; row <= 9; row++ {
				assert.Equal(t, row == tt.selected, strings.HasPrefix(rows[row], "│▎"), "key %s, row %d", tt.key, row)
			}
		}

		assert.Contains(t, r.Lines()[0], "gofi › Albums", "the Albums tab stays open")
	})
}

// TestFullListRows covers the Albums list of the full layout paging by the 25 rows its panel
// shows, as the 120x36 board does, rather than by the 13 of the compact layout.
//
// The footer names the rows shown, from the second album on. The cursor is on the last of them,
// the 26th album.
func TestFullListRows(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullModel(t)
		first := firstRow(r)

		r.Press("pgdown")

		assert.Equal(t, []int{first + 24}, cursorRows(t, r), "the 25 rows the Albums panel lists at 120x36")
		assert.Contains(t, r.Frame(), "2–26 of 40", "the cursor on row 26 scrolls the 25 rows by one")
	})
}

// TestFullMenu covers the source menu in the full layout:
//   - ctrl+s hangs it under the named source picker of the wide Albums panel.
//   - the sidebar lists the sources with the active one selected.
//   - enter makes another source active in both.
//   - a resize keeps the menu open only while the layout still draws the main panel.
//
// The mini player draws no menu, so a resize back to the compact layout shows whether the menu
// stayed open there.
func TestFullMenu(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := fullModel(t)
		r.Update(r.Key("ctrl+s"))
		require.Regexp(t, menuEntry, r.Frame())

		rows := r.Lines()
		top := []rune(rows[fullTop])

		assert.Equal(t, "source Local ▾ · sort Recently added ▾", string(top[79:117]))
		assert.Equal(t, '╭', []rune(rows[2])[82], "the menu's names line up under Local")
		assert.Equal(t, "│ ● Local     40 │", string([]rune(rows[3])[82:100]), "a count takes the cells of 1,046")
		assert.True(t, strings.HasPrefix(rows[10], "│▎ ● Local"), "the sidebar selects the active source")

		r.Update(r.Key("j"))
		r.Press("enter")

		rows = r.Lines()

		assert.NotRegexp(t, menuEntry, r.Frame())
		assert.Contains(t, rows[fullTop], "source server 1 ▾")
		assert.True(t, strings.HasPrefix(rows[10], "│  ● Local"))
		assert.True(t, strings.HasPrefix(rows[11], "│▎ ● server 1"), "the sidebar selects the new source")

		r.Update(r.Key("ctrl+s"))
		r.Size(100, 30)
		assert.Regexp(t, menuEntry, r.Frame(), "the compact layout keeps the menu")

		r.Size(60, 12)
		r.Size(100, 30)
		assert.NotRegexp(t, menuEntry, r.Frame(), "the mini player closes it")
	})
}

// TestFullSearch covers the Search view in the full layout. The search key opens it in place of the
// main panel, with the input in the centered search box. The sidebar selects no view while it
// shows, and esc goes back to the Albums view.
func TestFullSearch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := searchModel(t)
		r.Size(120, 36)
		searched(r, "boards")

		rows := r.Lines()

		assert.NotContains(t, rows[fullTop], "╭─ Albums ", "the Search view shows in the Albums view's place")
		assert.Contains(t, rows[0], "gofi › Search")
		assert.Equal(t, "▎/ boards▏", string([]rune(rows[0])[38:48]))
		assert.Contains(t, rows[fullTop], "╮╭─ Search ")
		assert.Equal(t, "│  ◉ Albums          2 │", string([]rune(rows[3])[:layout.SidebarWidth]))

		r.Update(r.Key("esc"))

		rows = r.Lines()

		assert.NotContains(t, rows[fullTop], "╭─ Search ", "esc closes the Search view")
		assert.Contains(t, rows[fullTop], "╮╭─ Albums ")
		assert.Equal(t, "│▎ ◉ Albums          2 │", string([]rune(rows[3])[:layout.SidebarWidth]))
	})
}

// fullModel builds the TUI at the 120x36 board's size over the local files and two servers, with
// the first page of the local files loaded. The local files list 40 albums, server 1 lists 30 and
// server 2 lists 20. The mouse is off. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the TUI.
func fullModel(t *testing.T) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{
		Settings: map[string]string{settings.MouseKey: "false"}, Options: nil,
		Sources: rig.Over(
			rig.ListingBrowser(source.LocalKey, 40, 40), rig.ListingBrowser("server:1", 30, 30),
			rig.ListingBrowser("server:2", 20, 20),
		),
		HoldTimers: false,
	})
	r.Size(80, 24)
	r.Size(120, 36)

	return r
}

// searchModel builds the TUI at 80x24 over the sources of the search boards, in display order:
// Local, Jellyfin and Navidrome in search, and Plex out of it. Each source lists 30 albums in every
// order a server offers, and finds nothing. The mouse is off. It is called inside a synctest
// bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the TUI.
func searchModel(t *testing.T) *rig.Rig {
	t.Helper()

	// entries lists each source with its name and whether it is in search.
	entries := []struct {
		// key is the source's key.
		key string
		// name is the source's display name.
		name string
		// inSearch is whether a search of every source asks it.
		inSearch bool
	}{
		{source.LocalKey, localName, true},
		{jellyfinKey, "Jellyfin", true},
		{navidromeKey, "Navidrome", true},
		{library.SearchPlexKey, "Plex", false},
	}

	srcs := make([]source.Connection, 0, len(entries))

	for _, entry := range entries {
		srcs = append(srcs, source.Connection{
			Player: source.Player{}, Browser: rig.ListingBrowser(entry.key, 30, 30), Artists: nil, Tracks: nil,
			Lists: nil, Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}, Link: nil,
			Art: nil, Avail: nil, Refresh: nil, Test: nil, Err: nil, Key: entry.key, Name: entry.name,
			Kind: "subsonic", Label: "Subsonic", Host: "", Sorts: catalog.AlbumSorts(), Status: source.StatusUnchecked,
			InSearch: entry.inSearch, PlaylistsOnly: false,
		})
	}

	r := rig.New(t, &rig.Config{
		Settings: map[string]string{settings.MouseKey: "false"}, Options: nil, Sources: srcs, HoldTimers: false,
	})
	r.Size(80, 24)

	return r
}

// typed hands the TUI the keys that type text, one rune at a time, without running their commands.
//
// Parameters:
//   - r: the TUI.
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the command of the last key, which is the debounce of the full text.
func typed(r *rig.Rig, text string) tea.Cmd {
	var cmd tea.Cmd

	for _, each := range text {
		cmd = r.Update(r.Key(string(each)))
	}

	return cmd
}

// searched opens the Search view and types query. It waits out the debounce of the last key and
// lands every source's answer.
//
// Parameters:
//   - r: the TUI.
//   - query: the text typed.
func searched(r *rig.Rig, query string) {
	r.Update(r.Key("/"))
	r.Run(typed(r, query))
}

// firstRow returns the frame row of the Albums view's first album, two rows below its header.
//
// Parameters:
//   - r: the TUI, showing the Albums view.
//
// Returns:
//   - int: the row.
func firstRow(r *rig.Rig) int {
	_, header := r.Cell("│  Album ")

	return header + 2
}

// cursorRows returns the frame rows that start in the selection's colors at the left edge inside
// the main panel of the full layout, which is where the list draws its cursor row.
//
// Parameters:
//   - t: the test.
//   - r: the TUI, in the full layout.
//
// Returns:
//   - []int: the rows, top down.
func cursorRows(t *testing.T, r *rig.Rig) []int {
	t.Helper()

	selected := designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, false))

	var rows []int

	for at, row := range r.Rows() {
		if designtest.CellStyle(t, row, layout.SidebarWidth+1) == selected {
			rows = append(rows, at)
		}
	}

	return rows
}
