// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// drawnYouTube draws the form as its dialog shows it, alone in the middle of a canvas of its own
// size, 64x17.
//
// Parameters:
//   - t: the test.
//   - f: the form.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - *style.Palette: the styles it was drawn with.
func drawnYouTube(t *testing.T, f *Form) (*canvas.Canvas, *style.Palette) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(dialogWidth, dialogHeight, pal.Base)
	titled(f).Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: dialogWidth, Height: dialogHeight}, pal)

	return cv, pal
}

// shown is the form as its dialog shows it, titled as the dialog is, so a test draws and fits it as
// the dialog does.
type shown struct {
	*Form

	// title is the dialog's title.
	title string
}

// titled returns the form as its dialog shows it, titled Add YouTube, or Edit YouTube for an edit.
//
// Parameters:
//   - f: the form.
//
// Returns:
//   - *shown: the titled form.
func titled(f *Form) *shown {
	if f.editing != "" {
		return &shown{Form: f, title: "Edit YouTube"}
	}

	return &shown{Form: f, title: "Add YouTube"}
}

// Draw draws the form in the middle of area, titled as its dialog is.
//
// Parameters:
//   - cv: the canvas.
//   - area: the area to center the form in.
//   - pal: the palette.
func (s *shown) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	s.Form.Draw(cv, area, s.title, pal)
}

// TestYouTubeFormLook covers the colors of the form as its board draws them:
//   - the check's mark in the success color.
//   - a checked row's box filled in the accent, and an unchecked one's empty in text-dim.
//   - the titles bold and the notes dim.
//   - a checked row's labels muted and its client ID in the body text.
//   - an unchecked row's labels, browser, and arrow dim, in place.
func TestYouTubeFormLook(t *testing.T) {
	t.Parallel()

	f := youtubeFormBoard(t)
	cv, pal := drawnYouTube(t, f)
	lines := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, style.GlyphChecked, string([]rune(lines[googleRow])[4]))
	assert.Equal(t, style.GlyphUnchecked, string([]rune(lines[cookiesRow])[4]))

	for _, tt := range []struct {
		style canvas.Style
		name  string
		col   int
		row   int
	}{
		{name: "check", col: 3, row: 2, style: pal.Style(theme.Success, theme.Surface, false)},
		{name: "checked box", col: 4, row: googleRow, style: pal.Style(theme.Accent, theme.Surface, false)},
		{name: "unchecked box", col: 4, row: cookiesRow, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{name: "title", col: 6, row: cookiesRow, style: pal.Style(theme.Text, theme.Surface, true)},
		{name: "note", col: 6, row: cookiesRow + 1, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{name: "checked label", col: 6, row: 11, style: pal.Style(theme.TextMuted, theme.Surface, false)},
		{name: "client ID", col: 7, row: 12, style: pal.Style(theme.Text, theme.SurfaceAlt, false)},
		{name: "unchecked label", col: 6, row: 6, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{name: "browser", col: 7, row: 7, style: pal.Style(theme.TextDim, theme.SurfaceAlt, false)},
		{name: "arrow", col: 31, row: 7, style: pal.Style(theme.TextDim, theme.SurfaceAlt, false)},
		{name: "secret line", col: 35, row: 13, style: pal.Style(theme.BorderFocus, theme.Surface, false)},
	} {
		assert.Equal(t, tt.style, cv.StyleAt(tt.col, tt.row), tt.name)
	}

	f.cookies, f.google = true, false
	f.focus = browserControl
	cv, pal = drawnYouTube(t, f)

	assert.Equal(t, pal.Style(theme.Text, theme.SurfaceAlt, false), cv.StyleAt(7, 7), "the checked browser")
	assert.Equal(t, pal.Style(theme.TextMuted, theme.SurfaceAlt, false), cv.StyleAt(31, 7), "its arrow")
	assert.Equal(t, style.GlyphUnderline, string([]rune(strings.Split(cv.Plain(), "\n")[8])[6]), "the picker's line")
	assert.Equal(t, pal.Style(theme.TextDim, theme.SurfaceAlt, false), cv.StyleAt(7, 12), "the unchecked client ID")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(4, googleRow), "its box")
}

// TestYouTubeFormStatus covers the form's status line. It shows the check of yt-dlp, and a refusal
// or a failure in its place. The check shows again once an edit clears the refusal.
func TestYouTubeFormStatus(t *testing.T) {
	t.Parallel()

	f := youtubeFormBoard(t)

	line := func() string {
		cv, _ := drawnYouTube(t, f)

		return strings.TrimSpace(strings.Trim(strings.Split(cv.Plain(), "\n")[2], "│"))
	}

	assert.Equal(t, "✓ yt-dlp 2026.08.19 · deno 2.9.7", line())

	f.clientSecret.Wipe()
	assert.Nil(t, f.Submit())
	assert.Equal(t, "× Enter the client secret", line())

	youtubeKeys(t, f, "x")
	assert.Equal(t, "✓ yt-dlp 2026.08.19 · deno 2.9.7", line())

	*f.status = form.Status{Text: "The Google account denied access", Tone: form.ToneFailed}
	assert.Equal(t, "× The Google account denied access", line(), "a failure the dialog writes shows in its place")
}

// TestYouTubeFormZones covers the zones of the form. They are each row, label, and field, and the
// buttons, which the clicks find by their place in the focus order.
func TestYouTubeFormZones(t *testing.T) {
	t.Parallel()

	board := youtubeFormBoard(t)
	cv, _ := drawnYouTube(t, board)

	tag := func(col, row int) any {
		var found any

		for _, zone := range cv.Zones() {
			if col >= zone.Cells.Col && col < zone.Cells.Col+zone.Cells.Width && row >= zone.Cells.Row && row < zone.Cells.Row+zone.Cells.Height {
				found = zone.Tag
			}
		}

		return found
	}

	for _, tt := range []struct {
		col, row, want int
	}{
		{col: 4, row: cookiesRow, want: cookiesControl},
		{col: 8, row: cookiesRow + 1, want: cookiesControl},
		{col: 8, row: 7, want: browserControl},
		{col: 40, row: 6, want: profileControl},
		{col: 8, row: googleRow, want: googleControl},
		{col: 8, row: 12, want: clientIDControl},
		{col: 40, row: 12, want: secretControl},
		{col: 42, row: buttonsRow, want: cancelControl},
		{col: 52, row: buttonsRow, want: addControl},
	} {
		assert.Equal(t, dialog.ControlZone{Index: tt.want}, tag(tt.col, tt.row), "%d,%d", tt.col, tt.row)
	}
}

// TestYouTubeFits covers the rows the Add and Edit YouTube dialogs keep.
//
// Both show whole in the 22 rows a 120x28 window gives them.
//
// In the compact layout's 15 rows at 80x24, Add leaves out the row below its buttons and the one
// below its top border. Edit leaves out those, the one below the status line, the one under the
// Name field, and the one under the Google account's fields. Every row with something on it still
// shows.
func TestYouTubeFits(t *testing.T) {
	t.Parallel()

	without := func(height int, left ...int) []int {
		var rows []int

		for row := range height {
			if !slices.Contains(left, row) {
				rows = append(rows, row)
			}
		}

		return rows
	}

	add := youtubeFormBoard(t)
	edit := ytEdit(t, newFakeYouTube(t), boardCookiesLogin())
	editHeight := dialogHeight + nameRows

	for _, tt := range []struct {
		f    *Form
		name string
		want []int
		room int
	}{
		{name: "add at 120x28", f: add, room: 22, want: without(dialogHeight)},
		{name: "edit at 120x28", f: edit, room: 22, want: without(editHeight)},
		{name: "add at 80x24", f: add, room: 15, want: without(dialogHeight, 15, 1)},
		{name: "edit at 80x24", f: edit, room: 15, want: without(editHeight, 18, 1, 3, 6, 16)},
	} {
		height := dialogHeight
		if tt.f.editing != "" {
			height += nameRows
		}

		assert.Equal(t, tt.want, box.KeptRows(height, tt.room, tt.f.Gaps()), tt.name)

		pal := designtest.Palette(t)
		cv := canvas.New(120, tt.room, pal.Base)
		box.DrawFitted(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: tt.room}, titled(tt.f), pal)

		rect, ok := box.Drawn(cv)
		require.True(t, ok, tt.name)
		assert.Equal(t, len(tt.want), rect.Height, tt.name)

		for _, text := range []string{"✓ yt-dlp", cookiesNote, browserCopy, googleNote, signindialog.ClientIDCopy, box.CancelCopy} {
			assert.Contains(t, cv.Plain(), text, tt.name)
		}
	}
}
