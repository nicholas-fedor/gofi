// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Toast stack geometry on the notifications board.
const (
	// boardStackTop is the canvas row of the stack's first toast on the board.
	boardStackTop = 19
	// boardStackRows is how many rows the board's stack takes.
	boardStackRows = 3 * toastHeight
	// boardStackCol is the canvas column of the stack's left gutter on the board.
	boardStackCol = 67
	// boardStackCells is how many columns the board's stack takes, with its two gutters.
	boardStackCells = toastWidth + 2*toastGutter
)

// boardMainPanel is the main panel of the full layout at 120x36, where the board's stack sits.
var boardMainPanel = layout.Rect{Col: 24, Row: 1, Width: 96, Height: 29}

// boardToasts returns the stack the notifications board shows: the audio device error, the Plex
// warning and the scrobble info, oldest first.
//
// Returns:
//   - toastState: the stack.
func boardToasts() toastState {
	return toastState{shown: []toast{
		{
			expires: time.Time{}, title: "Audio device unavailable",
			body: "ALSA: device busy · run gofi doctor", kind: toastError,
		},
		{expires: time.Time{}, title: "Plex not linked", body: "Open Sources to sign in", kind: toastWarning},
		{
			expires: time.Time{}, title: "3 scrobbles queued", body: "Sent when Last.fm is reachable",
			kind: toastInfo,
		},
	}}
}

// notificationsFrame returns the rows of the notifications board's frame.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []string: the rows.
func notificationsFrame(t *testing.T) []string {
	t.Helper()

	return frameRegion(t, "notifications-errors-120x36.txt", &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 36})
}

// dotted returns a canvas filled with dots, so a test sees which cells a drawing leaves alone.
//
// Parameters:
//   - width: the number of columns.
//   - height: the number of rows.
//   - pal: the styles to draw with.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func dotted(width, height int, pal *style.Palette) *canvas.Canvas {
	cv := canvas.New(width, height, pal.Base)

	for row := range height {
		cv.Text(0, row, strings.Repeat(".", width), pal.Base, -1)
	}

	return cv
}

// dots returns the rows of a dotted canvas that nothing was drawn on.
//
// Parameters:
//   - width: the number of columns.
//   - height: the number of rows.
//
// Returns:
//   - []string: the rows.
func dots(width, height int) []string {
	rows := make([]string, height)
	for row := range rows {
		rows[row] = strings.Repeat(".", width)
	}

	return rows
}

// cut returns the cells of a row from col on, width cells long.
//
// Parameters:
//   - row: the row.
//   - col: the first column.
//   - width: how many cells to keep.
//
// Returns:
//   - string: the cells.
func cut(row string, col, width int) string {
	return string([]rune(row)[col : col+width])
}

// TestToastsPanelRegion covers the stack drawn into a canvas the size of the board's main
// panel: the stack's cells match the board, and every other cell is left alone.
func TestToastsPanelRegion(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: boardMainPanel.Width, Height: boardMainPanel.Height}
	cv := dotted(panel.Width, panel.Height, pal)
	stack := boardToasts()

	drawToasts(cv, &panel, &stack, pal)

	frame := notificationsFrame(t)
	rows := strings.Split(cv.Plain(), "\n")
	top, left := boardStackTop-boardMainPanel.Row, boardStackCol-boardMainPanel.Col
	untouched := strings.Repeat(".", panel.Width)

	for row := range rows {
		if row < top || row >= top+boardStackRows {
			assert.Equal(t, untouched, rows[row], "row %d", row)

			continue
		}

		board := boardMainPanel.Row + row
		assert.Equal(t, cut(frame[board], boardStackCol, boardStackCells), cut(rows[row], left, boardStackCells),
			"row %d", row)
		assert.Equal(t, strings.Repeat(".", left), cut(rows[row], 0, left), "row %d left of the stack", row)
		right := panel.Width - left - boardStackCells
		assert.Equal(t, strings.Repeat(".", right), cut(rows[row], left+boardStackCells, right),
			"row %d right of the stack", row)
	}
}

// TestDrawToastsFit covers panels smaller than the board: a short panel shows the newest toast
// that fits, a narrow one cuts the title and body short, and a panel too narrow or too short
// for any toast, or an empty stack, draws nothing.
func TestDrawToastsFit(t *testing.T) {
	t.Parallel()

	device := toastState{shown: []toast{{
		expires: time.Time{}, title: "Audio device unavailable", body: "ALSA: device busy", kind: toastError,
	}}}

	// tests lists each panel and stack with the rows of the canvas it should draw.
	tests := []struct {
		// name names the case.
		name string
		// state is the stack.
		state toastState
		// want are the canvas rows.
		want []string
		// width is the width of the panel and the canvas.
		width int
		// height is the height of the panel and the canvas.
		height int
	}{
		{
			name:   "a short panel shows the newest toast",
			state:  boardToasts(),
			width:  30,
			height: 8,
			want: []string{
				"..............................",
				"..............................",
				"..............................",
				". ╭─ i 3 scrobbles queued ─╮ .",
				". │ Sent when Last.fm is … │ .",
				". ╰────────────────────────╯ .",
				"..............................",
				"..............................",
			},
		},
		{
			name:   "a narrow panel cuts the title short",
			state:  device,
			width:  24,
			height: 6,
			want: []string{
				"........................",
				". ╭─ × Audio devic… ─╮ .",
				". │ ALSA: device bu… │ .",
				". ╰──────────────────╯ .",
				"........................",
				"........................",
			},
		},
		{name: "too narrow", state: device, want: dots(12, 8), width: 12, height: 8},
		{name: "too short", state: device, want: dots(30, 5), width: 30, height: 5},
		{name: "no toasts", state: toastState{shown: nil}, want: dots(30, 8), width: 30, height: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pal := gofiPalette(t)
			cv := dotted(tt.width, tt.height, pal)
			panel := layout.Rect{Col: 0, Row: 0, Width: tt.width, Height: tt.height}

			drawToasts(cv, &panel, &tt.state, pal)

			assert.Equal(t, tt.want, strings.Split(cv.Plain(), "\n"))
		})
	}
}

// TestToastColors covers the colors of each kind: the border and mark in the kind's color, the
// bold title in the text color and the body muted, all on the surface, with the gutter on the
// panel background over the selection colors of a cursor row.
func TestToastColors(t *testing.T) {
	t.Parallel()

	// tests lists each kind with its title and the color of its border and mark.
	tests := []struct {
		// name names the case.
		name string
		// title is the toast's title.
		title string
		// mark is the kind's mark.
		mark string
		// tone is the kind's color.
		tone theme.Token
		// kind is the kind.
		kind toastKind
	}{
		{name: "error", title: "Audio device unavailable", mark: "×", tone: theme.Error, kind: toastError},
		{name: "warning", title: "Plex not linked", mark: "▲", tone: theme.Warning, kind: toastWarning},
		{name: "info", title: "3 scrobbles queued", mark: "i", tone: theme.Accent, kind: toastInfo},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pal := gofiPalette(t)
			cv := canvas.New(boardMainPanel.Width, 6, pal.Cursor)
			panel := layout.Rect{Col: 0, Row: 0, Width: boardMainPanel.Width, Height: 6}
			stack := toastState{shown: []toast{{expires: time.Time{}, title: tt.title, body: "Body", kind: tt.kind}}}

			drawToasts(cv, &panel, &stack, pal)

			rows := strings.Split(cv.Render(), "\n")
			edge := styleCode(t, pal.Style(tt.tone, theme.Surface, false))
			gutter := styleCode(t, pal.Style(theme.Text, theme.Background, false))

			assert.Equal(t, edge, styleAt(t, rows[1], style.CornerTopLeft), "border")
			assert.Equal(t, edge, styleAt(t, rows[1], tt.mark), "mark")
			assert.Equal(t, styleCode(t, pal.Style(theme.Text, theme.Surface, true)), styleAt(t, rows[1], tt.title),
				"title")
			assert.Equal(t, styleCode(t, pal.Style(theme.TextMuted, theme.Surface, false)), styleAt(t, rows[2], "Body"),
				"body")
			assert.Equal(t, edge, styleAt(t, rows[3], style.CornerBottomLeft), "bottom border")
			// The cursor row runs up to the gutter, one cell left of the toast.
			before := strings.Repeat(" ", panel.Width-1-toastInset-toastWidth)
			assert.True(t, strings.HasPrefix(rows[2], styleCode(t, pal.Cursor)+before+gutter+" "+edge+style.EdgeVertical),
				"the gutter is on the panel background: %q", rows[2])
		})
	}
}
