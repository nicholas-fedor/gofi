// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sidebar

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// boardSidebar returns the sidebar the 120x36 Albums board shows, with 18 entries queued, the
// Albums view open, and Local selected among four sources.
//
// Returns:
//   - Values: the sidebar.
func boardSidebar() Values {
	return Values{
		Views: []View{
			{Icon: style.IconArtists, Title: "Artists", Note: "", Number: 1, Header: false},
			{Icon: style.IconAlbums, Title: "Albums", Note: "", Number: 2, Header: false},
			{Icon: style.IconTracks, Title: "Tracks", Note: "", Number: 3, Header: false},
			{Icon: style.IconPlaylists, Title: "Playlists", Note: "", Number: 4, Header: false},
			{Icon: style.IconQueue, Title: "Queue", Note: "18", Number: 5, Header: false},
			{Icon: style.IconRadio, Title: "Radio", Note: "", Number: 6, Header: false},
			{Icon: "", Title: "Sources", Note: "", Number: 7, Header: true},
		},
		Sources: []Source{
			{Name: "Local", Mark: style.GlyphStatus, Label: "1,046", Tone: theme.Success, LabelTone: theme.TextDim},
			{Name: "Jellyfin", Mark: style.GlyphStatus, Label: "", Tone: theme.TextDim, LabelTone: theme.TextDim},
			{Name: "Navidrome", Mark: style.GlyphStatus, Label: "2,104", Tone: theme.Success, LabelTone: theme.TextDim},
			{Name: "Plex", Mark: style.GlyphSignIn, Label: "sign in", Tone: theme.Warning, LabelTone: theme.Warning},
		},
		Cursor: -1, Open: 2, Active: 0, Settings: false, Empty: false,
	}
}

// boardLists returns gofi's built-in lists as the full layout boards list them.
//
// Returns:
//   - []List: the lists.
func boardLists() []List {
	return []List{
		{Icon: style.GlyphStarOutline, Title: "Favorites", Ref: "favorites"},
		{Icon: style.GlyphRecent, Title: "Recently played", Ref: "recent"},
	}
}

// sidebarRows draws a sidebar in a window of a height and returns its rows, as plain text or as
// rendered.
//
// Parameters:
//   - t: the test.
//   - height: the window's height in cells.
//   - side: the sidebar.
//
// Returns:
//   - plain: the rows as plain text.
//   - rendered: the rows with their escape sequences.
func sidebarRows(t *testing.T, height int, side *Values) (plain, rendered []string) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(24, height, pal.Base)

	Draw(cv, side, pal)

	return strings.Split(cv.Plain(), "\n"), strings.Split(cv.Render(), "\n")
}

// TestDrawSidebar covers the sidebar selecting the open view, the selected source, and Settings
// while its view shows and the row under the cursor in the selection colors without the marker.
func TestDrawSidebar(t *testing.T) {
	t.Parallel()

	// tests lists a change to the board's sidebar with the rows it should draw, keyed by row.
	tests := []struct {
		change func(side *Values)
		wants  map[int]string
		name   string
	}{
		{
			name:   "the boards",
			change: func(*Values) {},
			wants: map[int]string{
				1:  "╭─ Library ────────────╮",
				2:  "│  ♫ Artists         1 │",
				3:  "│▎ ◉ Albums          2 │",
				5:  "│  ◇ Playlists       4 │",
				6:  "│  ≡ Queue 18        5 │",
				9:  "│  SOURCES           7 │",
				10: "│▎ ● Local       1,046 │",
				11: "│  ● Jellyfin          │",
				13: "│  ▲ Plex      sign in │",
				14: "│  + Add source        │",
				28: "│  ⛭ Settings          │",
				29: "╰──────────────────────╯",
			},
		},
		{
			name:   "the SOURCES header",
			change: func(side *Values) { side.Open = 7 },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 9: "│▎ SOURCES           7 │"},
		},
		{
			name:   "no view or source selected",
			change: func(side *Values) { side.Open, side.Active = 0, -1 },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 10: "│  ● Local       1,046 │"},
		},
		{
			name:   "Settings",
			change: func(side *Values) { side.Settings = true },
			wants:  map[int]string{28: "│▎ ⛭ Settings          │"},
		},
		{
			name:   "gofi's built-in lists follow the views",
			change: func(side *Values) { side.Lists = boardLists() },
			wants: map[int]string{
				7: "│  ◎ Radio           6 │", 8: "│  ☆ Favorites         │", 9: "│  ↺ Recently played   │",
				11: "│  SOURCES           7 │", 12: "│▎ ● Local       1,046 │",
			},
		},
		{
			name:   "a built-in list's detail selects its row in the Playlists view's place",
			change: func(side *Values) { side.Lists, side.Open, side.OpenList = boardLists(), 4, "recent" },
			wants:  map[int]string{5: "│  ◇ Playlists       4 │", 8: "│  ☆ Favorites         │", 9: "│▎ ↺ Recently played   │"},
		},
		{
			name:   "the first run lists none yet",
			change: func(side *Values) { side.Empty = true },
			wants:  map[int]string{10: "│    none yet          │", 11: "│  + Add source        │"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			side := boardSidebar()
			tt.change(&side)

			rows, _ := sidebarRows(t, 36, &side)
			for row, want := range tt.wants {
				assert.Equal(t, want, rows[row], "row %d", row)
			}
		})
	}
}

// TestSidebarFit covers the sidebar cutting long source names before their counts, and keeping the
// sources that do not fit above Settings out, along with the row that adds a source.
func TestSidebarFit(t *testing.T) {
	t.Parallel()

	side := boardSidebar()
	side.Views[4].Note = ""
	side.Sources[0].Name = "a very long server name"
	side.Sources[1].Name = "another very long server name"

	for i := range 12 {
		side.Sources = append(side.Sources, Source{
			Name: "server " + strconv.Itoa(i), Mark: style.GlyphStatus, Label: "", Tone: theme.TextDim,
			LabelTone: theme.TextDim,
		})
	}

	// The lowest full layout's sidebar is 21 rows tall.
	rows, _ := sidebarRows(t, 28, &side)

	assert.Equal(t, "│  ≡ Queue           5 │", rows[6], "a note left out leaves the row")
	assert.Equal(t, "│▎ ● a very lo…  1,046 │", rows[10], "the name keeps two cells before the count")
	assert.Equal(t, "│  ● another very lon… │", rows[11])
	assert.Equal(t, "│  ● server 5          │", rows[19], "the last source that fits")
	assert.Equal(t, "│  ⛭ Settings          │", rows[20])
	assert.NotContains(t, strings.Join(rows, "\n"), caption.AddSourceLabel)
}

// TestSidebarColors covers the sidebar's styles from the 120x36 board.
//
// They are the surface behind it, muted icons, the dim queue length and counts, and the status
// colors of the sources. The selected rows take the selection colors with the accent marker and the
// name in bold.
func TestSidebarColors(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	side := boardSidebar()
	_, rows := sidebarRows(t, 36, &side)

	// tests lists a text of the sidebar, the row it is on, and the style it should have.
	tests := []struct {
		text  string
		style canvas.Style
		row   int
	}{
		{text: "Library", row: 1, style: pal.Style(theme.TextMuted, theme.Surface, true)},
		{text: "╭", row: 1, style: pal.Style(theme.Border, theme.Surface, false)},
		{text: "♫", row: 2, style: pal.Style(theme.TextMuted, theme.Surface, false)},
		{text: "Artists", row: 2, style: pal.Style(theme.Text, theme.Surface, false)},
		{text: "▎", row: 3, style: pal.Style(theme.Accent, theme.SelectionBg, false)},
		{text: "◉", row: 3, style: pal.Style(theme.SelectionFg, theme.SelectionBg, false)},
		{text: "Albums", row: 3, style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
		{text: "18", row: 6, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "SOURCES", row: 9, style: pal.Style(theme.TextDim, theme.Surface, true)},
		{text: "Local", row: 10, style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
		{text: "●", row: 11, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "●", row: 12, style: pal.Style(theme.Success, theme.Surface, false)},
		{text: "2,104", row: 12, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "sign in", row: 13, style: pal.Style(theme.Warning, theme.Surface, false)},
		{text: "Add source", row: 14, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "⛭", row: 28, style: pal.Style(theme.TextMuted, theme.Surface, false)},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s on row %d", tt.text, tt.row), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestSidebarCursor covers the row under the cursor taking the selection colors without the marker,
// and the border taking the focus colors while the sidebar has focus.
func TestSidebarCursor(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	side := boardSidebar()
	side.Cursor = 0

	plain, rows := sidebarRows(t, 36, &side)

	assert.Equal(t, "│  ♫ Artists         1 │", plain[2])
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true)),
		designtest.StyleAt(t, rows[2], "Artists"))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.BorderFocus, theme.Surface, false)),
		designtest.StyleAt(t, rows[1], "╭"))
}

// TestSidebarTargets covers the rows the sidebar's cursor stops on, which are every view and
// built-in list, the sources the window's height leaves room for, the add source row, and Settings.
func TestSidebarTargets(t *testing.T) {
	t.Parallel()

	side := boardSidebar()
	views := len(side.Views)

	targets := side.Targets(36)
	assert.Len(t, targets, views+len(side.Sources)+2)
	assert.Equal(t, ViewZone{Number: 1}, targets[0])
	assert.Equal(t, []any{SourceZone{Index: 3}, AddSourceZone{}, SettingsZone{}}, targets[views+3:])

	// A window 20 rows high leaves the sidebar room for two sources alone.
	assert.Equal(t, []any{SourceZone{Index: 0}, SourceZone{Index: 1}, SettingsZone{}}, side.Targets(20)[views:])
	assert.Len(t, side.Targets(16), views+1, "no room leaves the views and Settings")

	// The built-in lists come between Radio and the SOURCES header, and take two rows from the
	// sources.
	side.Lists = boardLists()
	listed := side.Targets(36)
	assert.Equal(t, []any{ViewZone{Number: 6}, ListZone{Ref: "favorites"}, ListZone{Ref: "recent"}, ViewZone{Number: 7}},
		listed[5:9])
	assert.Equal(t, []any{SettingsZone{}}, side.Targets(20)[views+2:], "the lists take the two sources' rows")
	assert.Equal(t, []any{SourceZone{Index: 0}, SourceZone{Index: 1}, SettingsZone{}}, side.Targets(22)[views+2:])
}
