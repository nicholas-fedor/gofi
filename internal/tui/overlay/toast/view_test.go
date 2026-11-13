// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// boardPanelWidth is the width of the full layout's main panel at 120x36, where the
// notifications board's stack sits.
const boardPanelWidth = 96

// zoneTag is the zone a test marks a toast with: its place in the stack.
type zoneTag struct {
	// index is the toast's place in the stack, oldest first.
	index int
}

// zoneOf returns the zone of the toast at a place in the stack.
//
// Parameters:
//   - index: the toast's place, oldest first.
//
// Returns:
//   - any: the toast's zoneTag.
func zoneOf(index int) any {
	return zoneTag{index: index}
}

// gofiPalette returns the palette of the default built-in theme.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}

// boardToasts returns the stack the notifications board shows: the audio device error, the Plex
// warning and the scrobble info, oldest first.
//
// Returns:
//   - Stack: the stack.
func boardToasts() Stack {
	return Stack{shown: []Item{
		{
			Expires: time.Time{}, Title: "Audio device unavailable",
			Body: "ALSA: device busy · run gofi doctor", Kind: ask.Error,
		},
		{Expires: time.Time{}, Title: "Plex not linked", Body: "Open Sources to sign in", Kind: ask.Warning},
		{
			Expires: time.Time{}, Title: "3 scrobbles queued", Body: "Sent when Last.fm is reachable",
			Kind: ask.Info,
		},
	}}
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

// styleAt returns the escape sequence of the style a rendered row draws text in.
//
// Parameters:
//   - t: the test.
//   - row: the rendered row.
//   - text: the text to find on it.
//
// Returns:
//   - string: the escape sequence of the last style set before the text.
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

// TestDrawZones covers the zone of each toast drawn: the tag of its place in the stack, past
// the toasts a short panel leaves out.
func TestDrawZones(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	stack := boardToasts()
	cv := canvas.New(30, 8, pal.Base)

	stack.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 30, Height: 8}, pal, zoneOf)

	zones := cv.Zones()
	require.Len(t, zones, 1, "the short panel shows the newest toast alone")
	assert.Equal(t, zoneTag{index: 2}, zones[0].Tag)
}

// TestDrawToastsFit covers panels smaller than the board:
//   - a short panel shows the newest toast that fits.
//   - a narrow one cuts the title and body short.
//   - a panel too narrow or too short for any toast, or an empty stack, draws nothing.
func TestDrawToastsFit(t *testing.T) {
	t.Parallel()

	device := Stack{shown: []Item{{
		Expires: time.Time{}, Title: "Audio device unavailable", Body: "ALSA: device busy", Kind: ask.Error,
	}}}

	// tests lists each panel and stack with the rows of the canvas it should draw.
	tests := []struct {
		// name names the case.
		name string
		// state is the stack.
		state Stack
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
		{name: "no toasts", state: Stack{shown: nil}, want: dots(30, 8), width: 30, height: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pal := gofiPalette(t)
			cv := dotted(tt.width, tt.height, pal)
			panel := layout.Rect{Col: 0, Row: 0, Width: tt.width, Height: tt.height}

			tt.state.Draw(cv, &panel, pal, zoneOf)

			assert.Equal(t, tt.want, strings.Split(cv.Plain(), "\n"))
		})
	}
}

// TestToastColors covers the colors of each kind:
//   - the border and mark in the kind's color.
//   - the bold title in the text color.
//   - the body muted.
//
// All of them sit on the surface. The gutter takes the panel background over the selection
// colors of a cursor row.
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
		kind ask.Kind
	}{
		{name: "error", title: "Audio device unavailable", mark: "×", tone: theme.Error, kind: ask.Error},
		{name: "warning", title: "Plex not linked", mark: "▲", tone: theme.Warning, kind: ask.Warning},
		{name: "info", title: "3 scrobbles queued", mark: "i", tone: theme.Accent, kind: ask.Info},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pal := gofiPalette(t)
			cv := canvas.New(boardPanelWidth, 6, pal.Cursor)
			panel := layout.Rect{Col: 0, Row: 0, Width: boardPanelWidth, Height: 6}
			stack := Stack{shown: []Item{{Expires: time.Time{}, Title: tt.title, Body: "Body", Kind: tt.kind}}}

			stack.Draw(cv, &panel, pal, zoneOf)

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
