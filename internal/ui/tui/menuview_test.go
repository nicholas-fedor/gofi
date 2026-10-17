// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// menuCanvas draws the source menu in a panel at the top left of a canvas the panel's size, and
// returns the canvas.
//
// Parameters:
//   - t: the test.
//   - panel: the panel, from the top left corner.
//   - picker: the column of the source picker.
//   - menu: the menu.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func menuCanvas(t *testing.T, panel layout.Rect, picker int, menu *sourceMenu) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(panel.Width, panel.Height, pal.Base)

	drawSourceMenu(cv, &panel, picker, menu, pal)

	return cv
}

// TestDrawSourceMenu covers where the menu goes and what it holds: under the picker with the
// names lined up beneath it, moved left where the panel ends, cut to the rows around the cursor
// in a short panel, with names cut short in a narrow one, and left out of a panel too short for
// any row.
func TestDrawSourceMenu(t *testing.T) {
	t.Parallel()

	design := designMenu()
	long := []menuEntry{
		{name: "A very long server name", count: 12, status: StatusConnected, counted: true},
		{name: "den", count: 0, status: StatusOffline, counted: false},
	}

	// tests lists each panel and menu with the rows of the canvas it should draw.
	tests := []struct {
		// name names the case.
		name string
		// entries are the sources the menu lists.
		entries []menuEntry
		// want are the canvas rows.
		want []string
		// panel is the panel the menu hangs in.
		panel layout.Rect
		// picker is the column of the source picker.
		picker int
		// cursor is the menu cursor.
		cursor int
	}{
		{
			name: "under the picker", entries: design, panel: layout.Rect{Col: 0, Row: 0, Width: 30, Height: 8}, picker: 5,
			cursor: 0,
			want: []string{
				"                              ",
				" ╭────────────────────╮       ",
				" │ ● Local      1,046 │       ",
				" │ ● Jellyfin         │       ",
				" │ ● Navidrome  2,104 │       ",
				" │ ▲ Plex     sign in │       ",
				" ╰────────────────────╯       ",
				"                              ",
			},
		},
		{
			name: "moved left at the edge", entries: design, panel: layout.Rect{Col: 0, Row: 0, Width: 26, Height: 8},
			picker: 20, cursor: 0,
			want: []string{
				"                          ",
				"   ╭────────────────────╮ ",
				"   │ ● Local      1,046 │ ",
				"   │ ● Jellyfin         │ ",
				"   │ ● Navidrome  2,104 │ ",
				"   │ ▲ Plex     sign in │ ",
				"   ╰────────────────────╯ ",
				"                          ",
			},
		},
		{
			name: "short panel follows the cursor", entries: design, panel: layout.Rect{Col: 0, Row: 0, Width: 26, Height: 6},
			picker: 5, cursor: 2,
			want: []string{
				"                          ",
				" ╭────────────────────╮   ",
				" │ ● Jellyfin         │   ",
				" │ ● Navidrome  2,104 │   ",
				" ╰────────────────────╯   ",
				"                          ",
			},
		},
		{
			name: "narrow panel cuts names", entries: long, panel: layout.Rect{Col: 0, Row: 0, Width: 20, Height: 6},
			picker: 4, cursor: 1,
			want: []string{
				"                    ",
				" ╭────────────────╮ ",
				" │ ● A very …  12 │ ",
				" │ × den  offline │ ",
				" ╰────────────────╯ ",
				"                    ",
			},
		},
		{
			name: "too short for a row", entries: design, panel: layout.Rect{Col: 0, Row: 0, Width: 30, Height: 4},
			picker: 5, cursor: 0,
			want: []string{
				"                              ",
				"                              ",
				"                              ",
				"                              ",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			menu := sourceMenu{entries: tt.entries, cursor: tt.cursor, open: true}
			got := menuCanvas(t, tt.panel, tt.picker, &menu).Plain()

			assert.Equal(t, strings.Join(tt.want, "\n"), got)
		})
	}
}

// TestMenuColors covers the colors of the menu: the entry under the cursor in the selection
// colors with a bold name, a success dot and a dim count when connected, a dim dot when not
// checked yet, the warning color for sign in, the error color for offline, and the focus border
// on the surface.
func TestMenuColors(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	entries := append(designMenu(), menuEntry{name: "den", count: 0, status: StatusOffline, counted: false})
	menu := sourceMenu{entries: entries, cursor: 0, open: true}
	rows := strings.Split(menuCanvas(t, layout.Rect{Col: 0, Row: 0, Width: 30, Height: 9}, 5, &menu).Render(), "\n")

	// tests lists a text of the menu, the row it is on and the style it should have.
	tests := []struct {
		// text is the text to find.
		text string
		// style is the style the text should have.
		style canvas.Style
		// row is the canvas row of the text.
		row int
	}{
		{text: "╭", row: 1, style: pal.Style(theme.BorderFocus, theme.Surface, false)},
		{text: "●", row: 2, style: pal.Style(theme.SelectionFg, theme.SelectionBg, false)},
		{text: "Local", row: 2, style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
		{text: "1,046", row: 2, style: pal.Style(theme.SelectionFg, theme.SelectionBg, false)},
		{text: "●", row: 3, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "Jellyfin", row: 3, style: pal.Style(theme.Text, theme.Surface, false)},
		{text: "●", row: 4, style: pal.Style(theme.Success, theme.Surface, false)},
		{text: "2,104", row: 4, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "▲", row: 5, style: pal.Style(theme.Warning, theme.Surface, false)},
		{text: "sign in", row: 5, style: pal.Style(theme.Warning, theme.Surface, false)},
		{text: "×", row: 6, style: pal.Style(theme.Error, theme.Surface, false)},
		{text: "offline", row: 6, style: pal.Style(theme.Error, theme.Surface, false)},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s on row %d", tt.text, tt.row), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, styleCode(t, tt.style), styleAt(t, rows[tt.row], tt.text))
		})
	}
}

// TestPickerAccent covers each picker taking the accent color while its own menu is open, and
// keeping its muted color while the other menu is open or neither is.
func TestPickerAccent(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	muted, accent := pal.Style(theme.TextMuted, theme.Background, false), pal.Style(theme.Accent, theme.Background, false)

	// tests lists which menu is open, with the style of the source picker and the sort picker.
	tests := []struct {
		name         string
		source, sort bool
		sourceStyle  canvas.Style
		sortStyle    canvas.Style
	}{
		{name: "closed", source: false, sort: false, sourceStyle: muted, sortStyle: muted},
		{name: "source menu", source: true, sort: false, sourceStyle: accent, sortStyle: muted},
		{name: "sort menu", source: false, sort: true, sourceStyle: muted, sortStyle: accent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := designView(t, "compact-albums-80x24.txt")
			vw.menu.open, vw.sort.open = tt.source, tt.sort

			spec := albumsPanel(&vw, &vw.shelf, layout.CompactMinWidth, 0, listRows(24), pal)
			require.Len(t, spec.Menus, 3)

			assert.Equal(t, localName+style.MenuArrow, spec.Menus[0].Text)
			assert.Equal(t, tt.sourceStyle, spec.Menus[0].Style)
			assert.Equal(t, "Recently added"+style.MenuArrow, spec.Menus[2].Text)
			assert.Equal(t, tt.sortStyle, spec.Menus[2].Style)
		})
	}
}

// TestDrawSortMenu covers the sort menu drawn as the source menu without its marks and labels:
// the order names two cells into the box, under the picker, the box four cells wider than the
// longest name, and the cursor's order bold in the selection colors. Where the box goes is
// [menu.Draw]'s, which TestDrawSourceMenu covers.
func TestDrawSortMenu(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	menu := newSortMenu()
	menu.offer(local.AlbumSorts())
	menu.cursor, menu.open = 1, true

	cv := canvas.New(24, 8, pal.Base)
	drawSortMenu(cv, &layout.Rect{Col: 0, Row: 0, Width: 24, Height: 8}, 4, menu.names(artistFilter{}), &menu, pal)

	assert.Equal(t, []string{
		"                        ",
		"  ╭────────────────╮    ",
		"  │ Recently added │    ",
		"  │ Name           │    ",
		"  │ Artist         │    ",
		"  │ Year           │    ",
		"  ╰────────────────╯    ",
		"                        ",
	}, strings.Split(cv.Plain(), "\n"))

	rows := strings.Split(cv.Render(), "\n")
	assert.Equal(t, styleCode(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true)), styleAt(t, rows[3], "Name"))
	assert.Equal(t, styleCode(t, pal.Style(theme.Text, theme.Surface, false)), styleAt(t, rows[4], "Artist"))
}

// TestMenuLabels covers the mark, label and label color of each status: the count once known
// for a source that is connected or not checked yet, and the status word in place of the count
// for one that needs attention.
func TestMenuLabels(t *testing.T) {
	t.Parallel()

	// tests lists each entry with how it should show.
	tests := []struct {
		// name names the case.
		name string
		// mark is the status mark.
		mark string
		// label is the text after the name.
		label string
		// tone is the color of the mark.
		tone theme.Token
		// labelTone is the color of the label.
		labelTone theme.Token
		// entry is the source.
		entry menuEntry
	}{
		{
			name: "connected with a count", entry: menuEntry{name: "Local", count: 1046, status: StatusConnected, counted: true},
			mark: "●", tone: theme.Success, label: "1,046", labelTone: theme.TextDim,
		},
		{
			name: "connected without a count", entry: menuEntry{name: "Local", count: 0, status: StatusConnected},
			mark: "●", tone: theme.Success, label: "", labelTone: theme.TextDim,
		},
		{
			name: "not checked yet", entry: menuEntry{name: "attic", count: 0, status: StatusUnchecked},
			mark: "●", tone: theme.TextDim, label: "", labelTone: theme.TextDim,
		},
		{
			name: "sign in hides the count", entry: menuEntry{name: "plex", count: 9, status: StatusSignIn, counted: true},
			mark: "▲", tone: theme.Warning, label: "sign in", labelTone: theme.Warning,
		},
		{
			name: "offline hides the count", entry: menuEntry{name: "den", count: 9, status: StatusOffline, counted: true},
			mark: "×", tone: theme.Error, label: "offline", labelTone: theme.Error,
		},
		{
			name: "unknown status", entry: menuEntry{name: "den", count: 0, status: Status(0)},
			mark: "●", tone: theme.TextDim, label: "", labelTone: theme.TextDim,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			look := lookOf(tt.entry.status)
			label, labelTone := menuLabel(&tt.entry, &look)

			assert.Equal(t, tt.mark, look.mark)
			assert.Equal(t, tt.tone, look.tone)
			assert.Equal(t, tt.label, label)
			assert.Equal(t, tt.labelTone, labelTone)
		})
	}
}

// TestSourceMenuFrame covers the open menu at 80x24 drawing over the album rows under it and
// leaving the rest of the frame as the closed menu draws it.
func TestSourceMenuFrame(t *testing.T) {
	t.Parallel()

	st := designState()
	open := designView(t, "albums-80x24-source-menu.txt")
	closed := open
	closed.menu.open = false

	openRows := strings.Split(render(80, 24, &st, &open, gofiPalette(t)).Plain(), "\n")
	closedRows := strings.Split(render(80, 24, &st, &closed, gofiPalette(t)).Plain(), "\n")

	for row := range openRows {
		if row >= 3 && row <= 8 {
			assert.NotEqual(t, closedRows[row], openRows[row], "row %d holds the menu", row)

			continue
		}

		assert.Equal(t, closedRows[row], openRows[row], "row %d", row)
	}

	assert.Contains(t, closedRows[5], "Massive Attack                1998")
}

// styleAt returns the escape sequence in effect where text first starts on a rendered row.
//
// Parameters:
//   - t: the test.
//   - row: a row of [canvas.Canvas.Render].
//   - text: the text to find.
//
// Returns:
//   - string: the last escape sequence before the text.
func styleAt(t *testing.T, row, text string) string {
	t.Helper()

	at := strings.Index(row, text)
	require.GreaterOrEqual(t, at, 0, "%q is on the row", text)

	start := strings.LastIndex(row[:at], "\x1b[")
	require.GreaterOrEqual(t, start, 0, "a style precedes %q", text)

	return row[start : start+strings.IndexByte(row[start:], 'm')+1]
}

// styleCode returns the escape sequence a canvas emits for a style.
//
// Parameters:
//   - t: the test.
//   - paint: the style.
//
// Returns:
//   - string: the escape sequence.
func styleCode(t *testing.T, paint canvas.Style) string {
	t.Helper()

	cv := canvas.New(1, 1, paint)
	cv.Text(0, 0, "x", paint, 1)

	out := cv.Render()

	return out[:strings.IndexByte(out, 'm')+1]
}
