// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// drawnYouTube draws a dialog alone in the middle of a 64x17 canvas, the form's size.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - *style.Palette: the styles it was drawn with.
func drawnYouTube(t *testing.T, d *youtubeDialog) (*canvas.Canvas, *style.Palette) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(youtubeWidth, youtubeHeight, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: youtubeWidth, Height: youtubeHeight}, pal)

	return cv, pal
}

// TestYouTubeFormLook covers the colors of the form as its board draws them: the check's mark in
// the success color, a checked row's box filled in the accent and an unchecked one's empty in
// text-dim, the titles bold, the notes dim, a checked row's labels muted and its client ID in the
// body text, and an unchecked row's labels, browser and arrow dim, in place.
func TestYouTubeFormLook(t *testing.T) {
	t.Parallel()

	d := youtubeFormBoard(t)
	cv, pal := drawnYouTube(t, d)
	lines := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, style.GlyphChecked, string([]rune(lines[youtubeGoogleRow])[4]))
	assert.Equal(t, style.GlyphUnchecked, string([]rune(lines[youtubeCookiesRow])[4]))

	for _, tt := range []struct {
		style canvas.Style
		name  string
		col   int
		row   int
	}{
		{name: "check", col: 3, row: 2, style: pal.Style(theme.Success, theme.Surface, false)},
		{name: "checked box", col: 4, row: youtubeGoogleRow, style: pal.Style(theme.Accent, theme.Surface, false)},
		{name: "unchecked box", col: 4, row: youtubeCookiesRow, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{name: "title", col: 6, row: youtubeCookiesRow, style: pal.Style(theme.Text, theme.Surface, true)},
		{name: "note", col: 6, row: youtubeCookiesRow + 1, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{name: "checked label", col: 6, row: 11, style: pal.Style(theme.TextMuted, theme.Surface, false)},
		{name: "client ID", col: 7, row: 12, style: pal.Style(theme.Text, theme.SurfaceAlt, false)},
		{name: "unchecked label", col: 6, row: 6, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{name: "browser", col: 7, row: 7, style: pal.Style(theme.TextDim, theme.SurfaceAlt, false)},
		{name: "arrow", col: 31, row: 7, style: pal.Style(theme.TextDim, theme.SurfaceAlt, false)},
		{name: "secret line", col: 35, row: 13, style: pal.Style(theme.BorderFocus, theme.Surface, false)},
	} {
		assert.Equal(t, tt.style, cv.StyleAt(tt.col, tt.row), tt.name)
	}

	d.cookies, d.google = true, false
	d.focus = youtubeBrowserControl
	cv, pal = drawnYouTube(t, d)

	assert.Equal(t, pal.Style(theme.Text, theme.SurfaceAlt, false), cv.StyleAt(7, 7), "the checked browser")
	assert.Equal(t, pal.Style(theme.TextMuted, theme.SurfaceAlt, false), cv.StyleAt(31, 7), "its arrow")
	assert.Equal(t, style.GlyphUnderline, string([]rune(strings.Split(cv.Plain(), "\n")[8])[6]), "the picker's line")
	assert.Equal(t, pal.Style(theme.TextDim, theme.SurfaceAlt, false), cv.StyleAt(7, 12), "the unchecked client ID")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(4, youtubeGoogleRow), "its box")
}

// TestYouTubeFormStatus covers the form's status line: the check of yt-dlp, a refusal in its
// place, and the check again once an edit clears the refusal.
func TestYouTubeFormStatus(t *testing.T) {
	t.Parallel()

	d := youtubeFormBoard(t)

	line := func() string {
		cv, _ := drawnYouTube(t, d)

		return strings.TrimSpace(strings.Trim(strings.Split(cv.Plain(), "\n")[2], "│"))
	}

	assert.Equal(t, "✓ yt-dlp 2026.08.19 · deno 2.9.7", line())

	d.clientSecret.Wipe()
	assert.Nil(t, d.add())
	assert.Equal(t, "× Enter the client secret", line())

	youtubeKeys(t, d, "x")
	assert.Equal(t, "✓ yt-dlp 2026.08.19 · deno 2.9.7", line())
}

// TestYouTubeClicks covers clicks on the form and the code step: a click on a row checks or
// unchecks it and focuses it, one on a dimmed field checks its row and focuses the field, one on
// a picker opens its menu, Cancel closes the dialog, and on the code step, Copy link copies and
// other places do nothing.
func TestYouTubeClicks(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)

	_, closed := d.Click(youtubeCookiesControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeCookies, checks(d))
	assert.Equal(t, youtubeCookiesControl, d.focus)

	_, closed = d.Click(youtubeSecretControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeBoth, checks(d))
	assert.Equal(t, youtubeSecretControl, d.focus)

	_, closed = d.Click(youtubeCookiesControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeGoogle, checks(d), "a second click unchecks the row")

	_, closed = d.Click(youtubeProfileControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeBoth, checks(d))
	assert.Equal(t, youtubeProfileControl, d.focus)
	assert.True(t, d.menu.open)

	cmd, closed := d.Click(-1)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.False(t, d.menu.open)

	_, closed = d.Click(youtubeGoogleControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeCookies, checks(d))

	_, closed = d.Click(youtubeCancelControl)
	assert.True(t, closed)

	code := youtubeCodeBoard(t)

	copied, closed := code.Click(youtubeCopyControl)
	assert.False(t, closed)
	assert.NotNil(t, copied)

	cmd, closed = code.Click(youtubeAddControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = code.Click(youtubeCodeCancelControl)
	assert.True(t, closed)
}

// TestYouTubeFormZones covers the zones of the form: each row, label and field, and the buttons,
// which the clicks reach by their place in the focus order.
func TestYouTubeFormZones(t *testing.T) {
	t.Parallel()

	cv, _ := drawnYouTube(t, youtubeFormBoard(t))

	tag := func(col, row int) any {
		var found any

		for _, zone := range cv.Zones() {
			if col >= zone.Col && col < zone.Col+zone.Width && row >= zone.Row && row < zone.Row+zone.Height {
				found = zone.Tag
			}
		}

		return found
	}

	for _, tt := range []struct {
		col, row, want int
	}{
		{col: 4, row: youtubeCookiesRow, want: youtubeCookiesControl},
		{col: 8, row: youtubeCookiesRow + 1, want: youtubeCookiesControl},
		{col: 8, row: 7, want: youtubeBrowserControl},
		{col: 40, row: 6, want: youtubeProfileControl},
		{col: 8, row: youtubeGoogleRow, want: youtubeGoogleControl},
		{col: 8, row: 12, want: youtubeClientIDControl},
		{col: 40, row: 12, want: youtubeSecretControl},
		{col: 42, row: youtubeButtonsRow, want: youtubeCancelControl},
		{col: 52, row: youtubeButtonsRow, want: youtubeAddControl},
	} {
		assert.Equal(t, formZone{index: tt.want}, tag(tt.col, tt.row), "%d,%d", tt.col, tt.row)
	}
}

// TestYouTubeFitsCompact covers the dialog in the compact layout at 80x24, whose 15 rows are
// shorter than it: it leaves out its blank rows first, so the status line, every way, the fields
// and the buttons still show inside its borders, on the form and on the code step, as in a
// short area of the full layout.
func TestYouTubeFitsCompact(t *testing.T) {
	t.Parallel()

	require.Equal(t, 15, dialogArea(80, 24).Height)

	rig, _ := youtubeRig(t)
	drain(t, rig.model, rig.model.resize(80, 24))
	drain(t, rig.model, rig.model.openYouTube(youtube.ModeGoogle))

	plain := rig.model.frame().Plain()
	for _, text := range []string{
		"╭─ Add YouTube", "✓ yt-dlp", cookiesCopy, cookiesNote, googleCopy, googleNote, clientIDCopy,
		"Cancel    Add source",
		"╰──────────────────────────────────────────────────────────────╯",
	} {
		assert.Contains(t, plain, text)
	}

	pal := designtest.Palette(t)
	code := canvas.New(plexWidth, 10, pal.Base)
	dialog.DrawFitted(code, &layout.Rect{Col: 0, Row: 0, Width: plexWidth, Height: 10}, youtubeCodeBoard(t), pal)

	for _, text := range []string{"Go to", "GQVQ-JKEC", "Waiting for approval", copyLinkCopy, "╰──"} {
		assert.Contains(t, code.Plain(), text)
	}
}

// TestYouTubeFits covers the rows the Add and Edit YouTube dialogs keep: both show whole in the
// 22 rows a 120x28 window gives them, and in the compact layout's 15 rows at 80x24, Add leaves out
// the row below its buttons and the one below its top border, and Edit leaves out those, the one
// below the status line, the one under the Name field and the one under the Google account's
// fields, so every row with something on it still shows.
func TestYouTubeFits(t *testing.T) {
	t.Parallel()

	require.Equal(t, 22, dialogArea(120, 28).Height)
	require.Equal(t, 15, dialogArea(80, 24).Height)

	without := func(height int, left ...int) []int {
		var rows []int

		for row := range height {
			if !slices.Contains(left, row) {
				rows = append(rows, row)
			}
		}

		return rows
	}

	add, edit := youtubeFormBoard(t), youtubeEdit(t, newFakeYouTube(t), boardCookiesLogin())
	editHeight := youtubeHeight + youtubeNameRows

	for _, tt := range []struct {
		d    *youtubeDialog
		name string
		want []int
		room int
	}{
		{name: "add at 120x28", d: add, room: 22, want: without(youtubeHeight)},
		{name: "edit at 120x28", d: edit, room: 22, want: without(editHeight)},
		{name: "add at 80x24", d: add, room: 15, want: without(youtubeHeight, 15, 1)},
		{name: "edit at 80x24", d: edit, room: 15, want: without(editHeight, 18, 1, 3, 6, 16)},
	} {
		height := youtubeHeight + tt.d.top()
		assert.Equal(t, tt.want, dialog.KeptRows(height, tt.room, tt.d.Gaps()), tt.name)

		pal := designtest.Palette(t)
		cv := canvas.New(120, tt.room, pal.Base)
		dialog.DrawFitted(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: tt.room}, tt.d, pal)

		box, ok := dialog.Box(cv)
		require.True(t, ok, tt.name)
		assert.Equal(t, len(tt.want), box.Height, tt.name)

		for _, text := range []string{"✓ yt-dlp", cookiesNote, browserCopy, googleNote, clientIDCopy, dialog.CancelCopy} {
			assert.Contains(t, cv.Plain(), text, tt.name)
		}
	}
}

// TestYouTubeCodeWithoutLink covers the code step without a code, while Google is asked for one:
// the line names Google's own device page, no code box shows, and the status line says why.
func TestYouTubeCodeWithoutLink(t *testing.T) {
	t.Parallel()

	src := Source{Key: boardYouTubeKey, Name: youtubeDisplay}
	d := newYouTubeSignIn(t.Context(), newFakeYouTube(t), testRun(t), designNow, &src)

	pal := designtest.Palette(t)
	cv := canvas.New(plexWidth, plexHeight, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: plexWidth, Height: plexHeight}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Sign in to YouTube")
	assert.Contains(t, plain, "Go to www.google.com/device and enter:")
	assert.Contains(t, plain, "◐ "+connectingCopy)
	assert.NotContains(t, plain, "╭───────────────────╮")

	plex := newPlexDialog(t.Context(), newFakePlex(t), testRun(t), designNow, "")
	require.Equal(t, plex.Gaps(), d.Gaps(), "the code step leaves out the Link Plex dialog's rows")
}
