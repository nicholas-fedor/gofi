// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// helpBoardBox returns where the help overlay board draws the overlay, border included.
func helpBoardBox() layout.Rect {
	return layout.Rect{Col: 14, Row: 7, Width: 92, Height: 16}
}

// helpBoardArea returns the area the overlay centers in on the board: the window above the
// player.
func helpBoardArea() layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}
}

// helpFrame returns the rows of the help overlay board's text frame.
func helpFrame(t *testing.T) []string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "design", "help-overlay-120x36.txt"))
	require.NoError(t, err)

	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// cutRows returns the part of each row inside box. The rows hold one cell per rune.
func cutRows(rows []string, box layout.Rect) []string {
	cut := make([]string, 0, box.Height)

	for _, row := range rows[box.Row : box.Row+box.Height] {
		cut = append(cut, string([]rune(row)[box.Col:box.Col+box.Width]))
	}

	return cut
}

// seedCanvas returns a canvas holding rows in the text style, with box filled with # so that
// only drawing can put the board's cells there.
func seedCanvas(rows []string, box layout.Rect, pal *style.Palette) *canvas.Canvas {
	cv := canvas.New(canvas.Width(rows[0]), len(rows), pal.Base)

	for i, row := range rows {
		cv.Text(0, i, row, pal.Text, -1)
	}

	for row := box.Row; row < box.Row+box.Height; row++ {
		cv.Text(box.Col, row, strings.Repeat("#", box.Width), pal.Text, -1)
	}

	return cv
}

// TestHelpGroups covers the table of key descriptions:
//   - every group and entry says something.
//   - no key press is described twice.
//   - the entries built from the key handling's own values read as the board shows them.
func TestHelpGroups(t *testing.T) {
	t.Parallel()

	groups := helpGroups(&view{tabs: tabSpecs(), tab: panelview.TabAlbums})
	described := map[string]string{}

	assert.Len(t, groups, 3)

	for _, group := range groups {
		assert.NotEmpty(t, group.Title)
		assert.NotEmpty(t, group.Entries, group.Title)

		for _, entry := range group.Entries {
			assert.NotEmpty(t, entry.Caps, group.Title)
			assert.NotEmpty(t, entry.Text, entry.Caps)
			assert.NotEmpty(t, entry.Keys, entry.Caps)

			for _, key := range entry.Keys {
				assert.NotContains(t, described, key, "%q is described by %q and %q", key, described[key], entry.Caps)
				described[key] = entry.Caps
			}
		}
	}

	assert.Equal(t, "1–7", described["1"], "the tab keys")
	assert.Equal(t, described["1"], described[panelview.TabSources.Key()], "the tab keys")
	assert.Equal(t, "seek ±5 s", groups[1].Entries[2].Text, "the seek step")
}

// TestViewHelp covers the group named after the open view. The Sources view shows SOURCES with its
// keys, which ? lists after the global table. A view without keys the help names shows none. None
// shows either while the Settings, Now playing or Search view covers the Sources view.
func TestViewHelp(t *testing.T) {
	t.Parallel()

	vw := view{tabs: tabSpecs(), tab: panelview.TabSources}
	groups := viewHelp(&vw)
	require.Len(t, groups, 1)
	assert.Equal(t, "SOURCES", groups[0].Title)

	keys := make([]string, 0, len(groups[0].Entries))
	for _, entry := range groups[0].Entries {
		keys = append(keys, entry.Caps+" "+entry.Text)
	}

	assert.Equal(t, []string{"n add", "e edit", "t test", "i in search", "x remove"}, keys,
		"the help names the keys the key line names")

	vw.search = shownSearch(t)
	assert.Empty(t, viewHelp(&vw))

	vw.search.Hide()
	vw.tab = panelview.TabAlbums
	assert.Empty(t, viewHelp(&vw))

	vw.tab = panelview.TabSources
	assert.Len(t, helpGroups(&vw), 4, "the Sources view's group follows the global table")
}

// TestDrawHelpBoard covers the overlay at 120x36, centered above the player. Every cell of its
// region matches the board. The screen around it keeps its characters, which the board shows
// dimmed.
func TestDrawHelpBoard(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	frame := helpFrame(t)
	box, area := helpBoardBox(), helpBoardArea()
	cv := seedCanvas(frame, box, pal)

	require.Len(t, frame, 36)
	require.NotEqual(t, cutRows(frame, box), cutRows(strings.Split(cv.Plain(), "\n"), box))

	help.Draw(cv, &area, helpGroups(&view{tabs: tabSpecs(), tab: panelview.TabAlbums}), pal)

	got := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, cutRows(frame, box), cutRows(got, box), "the overlay region")
	assert.Equal(t, frame, got, "the whole frame")
}

// TestDrawHelpStyles covers the colors of the overlay, as the board draws them, and of the
// dimmed screen behind it.
func TestDrawHelpStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	frame := helpFrame(t)
	area := helpBoardArea()
	cv := seedCanvas(frame, helpBoardBox(), pal)

	const cursorRow = 6

	art := color.RGBA{R: 99, G: 77, B: 50, A: 255}

	cv.Fill(0, cursorRow, 120, 1, pal.Cursor)
	cv.Text(1, 32, "▀", canvas.Style{FG: art, BG: art}, 1)
	cv.Fill(2, 32, 1, 1, pal.Art)

	help.Draw(cv, &area, helpGroups(&view{tabs: tabSpecs(), tab: panelview.TabAlbums}), pal)

	// tests lists cells with the style the board gives them.
	tests := []struct {
		// name names the cell.
		name string
		// want is the style of the cell.
		want canvas.Style
		// col is the column of the cell.
		col int
		// row is the row of the cell.
		row int
	}{
		{name: "corner", want: pal.Style(theme.BorderFocus, theme.Surface, false), col: 14, row: 7},
		{name: "side", want: pal.Style(theme.BorderFocus, theme.Surface, false), col: 105, row: 12},
		{name: "title", want: pal.Style(theme.Accent, theme.Surface, true), col: 17, row: 7},
		{name: "heading", want: pal.Style(theme.TextDim, theme.Surface, true), col: 47, row: 9},
		{name: "key", want: pal.Style(theme.Accent, theme.Surface, true), col: 77, row: 17},
		{name: "description", want: pal.Style(theme.TextMuted, theme.Surface, false), col: 57, row: 12},
		{name: "blank", want: pal.Style(theme.Text, theme.Surface, false), col: 60, row: 18},
		{name: "mouse line", want: pal.Style(theme.TextDim, theme.Surface, false), col: 17, row: 21},
		{name: "close hint", want: pal.Style(theme.TextDim, theme.Surface, false), col: 95, row: 21},
		{name: "dimmed text", want: pal.Style(theme.TextDim, theme.Background, false), col: 3, row: 3},
		{name: "dimmed cursor row", want: pal.Style(theme.TextDim, theme.SurfaceAlt, false), col: 110, row: cursorRow},
		{name: "cover art", want: canvas.Style{FG: art, BG: art}, col: 1, row: 32},
		{name: "art placeholder", want: pal.Art, col: 2, row: 32},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, cv.StyleAt(tt.col, tt.row))
		})
	}
}

// TestDrawHelpCompact covers the overlay at 80x24, inside the compact layout's main panel. The
// board's three columns are too wide, so they pack closer, with a single cell between them. The
// close hint takes a line of its own under the mouse line. The panel is too short for the whole
// box. So it leaves out the blank rows above the footer and below the top border, and every key
// shows.
func TestDrawHelpCompact(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(80, 24, pal.Base)
	area := dialog.Area(80, 24)
	box := layout.Rect{Col: 1, Row: 3, Width: 77, Height: 15}

	help.Draw(cv, &area, helpGroups(&view{tabs: tabSpecs(), tab: panelview.TabAlbums}), pal)

	assert.Equal(t, []string{
		"╭─ Keyboard shortcuts ──────────────────────────────────────────────────────╮",
		"│  GLOBAL                 PLAYBACK                  LISTS                   │",
		"│                                                                           │",
		"│  ?       this help      space   play / pause      ↑↓ j k  move            │",
		"│  /       search         n  p    next / prev track enter   open / play     │",
		"│  1–7     library views  ← →     seek ±5 s         a       add to queue    │",
		"│  tab     next panel     + −     volume            A       add album       │",
		"│  q       close          s  r    shuffle / repeat  v       list / grid     │",
		"│  Q       quit gofi      m       mute              esc     back            │",
		"│  ctrl+r  refresh source                           [ ]     change source   │",
		"│  ctrl+s  source menu                              *       favorite        │",
		"│  ctrl+o  sort menu                                P       add to playlist │",
		"│  Mouse: click selects · double-click plays · scroll                       │",
		"│  click the bar to seek                                          esc close │",
		"╰───────────────────────────────────────────────────────────────────────────╯",
	}, cutRows(strings.Split(cv.Plain(), "\n"), box))
}

// TestHelpKeysReachHandlers covers every key the help overlay names reaching a handler. From the
// Albums view of 120x36, with an album under the cursor and gofi keeping favorites and
// playlists, each key of the global table starts a command or changes the frame. Esc goes back
// from the album that enter opens, the Albums view's key opens it from the Artists view, and [
// and ] change the source among two. Each key of the SOURCES group does the same from the
// Sources view over the local files and a server.
func TestHelpKeysReachHandlers(t *testing.T) {
	t.Parallel()

	// helpKey is a key the help names, with the title of the group that names it.
	type helpKey struct {
		key   string
		group string
	}

	sources := sourcesview.Help().Title
	keys := []helpKey{}

	for _, group := range helpGroups(&view{tabs: tabSpecs(), tab: panelview.TabSources}) {
		for _, entry := range group.Entries {
			for _, key := range entry.Keys {
				keys = append(keys, helpKey{key: key, group: group.Title})
			}
		}
	}

	for _, each := range keys {
		key := each.key

		t.Run(each.group+" "+key, func(t *testing.T) {
			t.Parallel()

			m := newListsRig(t).m

			switch {
			case each.group == sources:
				m, _ = sourcesModel(t)
				pressAndLoad(t, m, namedKey(panelview.TabSources.Key()))
			case key == keymap.PrevSource || key == keymap.NextSource:
				m, _ = tabsModel(t, 120, 36, listingBrowser(source.LocalKey, 30, 30), listingBrowser("server:1", 30, 30))
			default:
			}

			pressAndLoad(t, m, namedKey(keymap.Down))

			switch {
			case each.group == sources:
				// The Sources view's keys act on the focused card.
			case key == keymap.Esc:
				pressAndLoad(t, m, namedKey(keymap.Enter))
			case key == panelview.TabAlbums.Key():
				pressAndLoad(t, m, namedKey(panelview.TabArtists.Key()))
			default:
			}

			before := m.View().Content
			_, cmd := m.Update(namedKey(key))

			assert.True(t, cmd != nil || m.View().Content != before, "the key starts a command or changes the frame")
		})
	}
}
