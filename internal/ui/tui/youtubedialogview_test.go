// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// drawnYouTube draws a dialog alone in the middle of a 64x20 canvas, the form's size.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - *palette: the styles it was drawn with.
func drawnYouTube(t *testing.T, d *youtubeDialog) (*canvas.Canvas, *palette) {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(youtubeWidth, youtubeHeight, pal.base)
	d.draw(cv, &rect{col: 0, row: 0, width: youtubeWidth, height: youtubeHeight}, pal)

	return cv, pal
}

// TestYouTubeFormLook covers the colors of the form as its board draws them: the check's mark in
// the success color, the chosen way's mark in the accent and the others dim, the titles bold, the
// notes dim, the chosen way's labels muted and its client ID in the body text, and the other
// way's labels, browser and arrow dim.
func TestYouTubeFormLook(t *testing.T) {
	t.Parallel()

	d := youtubeFormBoard(t)
	cv, pal := drawnYouTube(t, d)

	for _, tt := range []struct {
		style canvas.Style
		name  string
		col   int
		row   int
	}{
		{name: "check", col: 3, row: 2, style: pal.style(theme.Success, theme.Surface, false)},
		{name: "chosen mark", col: 4, row: youtubeGoogleRow, style: pal.style(theme.Accent, theme.Surface, false)},
		{name: "other mark", col: 4, row: youtubeNoneRow, style: pal.style(theme.TextDim, theme.Surface, false)},
		{name: "title", col: 6, row: youtubeNoneRow, style: pal.style(theme.Text, theme.Surface, true)},
		{name: "note", col: 6, row: youtubeNoneRow + 1, style: pal.style(theme.TextDim, theme.Surface, false)},
		{name: "chosen label", col: 6, row: 14, style: pal.style(theme.TextMuted, theme.Surface, false)},
		{name: "client ID", col: 7, row: 15, style: pal.style(theme.Text, theme.SurfaceAlt, false)},
		{name: "other label", col: 6, row: 9, style: pal.style(theme.TextDim, theme.Surface, false)},
		{name: "browser", col: 7, row: 10, style: pal.style(theme.TextDim, theme.SurfaceAlt, false)},
		{name: "arrow", col: 31, row: 10, style: pal.style(theme.TextDim, theme.SurfaceAlt, false)},
		{name: "secret line", col: 35, row: 16, style: pal.style(theme.BorderFocus, theme.Surface, false)},
	} {
		assert.Equal(t, tt.style, cv.StyleAt(tt.col, tt.row), tt.name)
	}

	d.choose(youtube.ModeCookies)
	d.focus = youtubeBrowserControl
	cv, pal = drawnYouTube(t, d)

	assert.Equal(t, pal.style(theme.Text, theme.SurfaceAlt, false), cv.StyleAt(7, 10), "the chosen browser")
	assert.Equal(t, pal.style(theme.TextMuted, theme.SurfaceAlt, false), cv.StyleAt(31, 10), "its arrow")
	assert.Equal(t, glyphUnderline, string([]rune(strings.Split(cv.Plain(), "\n")[11])[6]), "the picker's line")
	assert.Equal(t, pal.style(theme.TextDim, theme.SurfaceAlt, false), cv.StyleAt(7, 15), "the other client ID")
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

	d.clientSecret.wipe()
	assert.Nil(t, d.add())
	assert.Equal(t, "× Enter the client secret", line())

	youtubeKeys(t, d, "x")
	assert.Equal(t, "✓ yt-dlp 2026.08.19 · deno 2.9.7", line())
}

// TestYouTubeClicks covers clicks on the form and the code step: a click on a choice chooses it,
// one on a field of a way not chosen chooses the way and focuses the field, Cancel closes the
// dialog, and on the code step, Copy link copies and other places do nothing.
func TestYouTubeClicks(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)

	_, closed := d.click(youtubeCookiesControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeCookies, d.mode)
	assert.Equal(t, youtubeBrowserControl, d.focus, "the choice moves on to its first field")

	_, closed = d.click(youtubeSecretControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeGoogle, d.mode)
	assert.Equal(t, youtubeSecretControl, d.focus)

	_, closed = d.click(youtubeProfileControl)
	assert.False(t, closed)
	assert.Equal(t, youtube.ModeCookies, d.mode)

	cmd, closed := d.click(-1)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.click(youtubeCancelControl)
	assert.True(t, closed)

	code := youtubeCodeBoard(t)

	copied, closed := code.click(youtubeCopyControl)
	assert.False(t, closed)
	assert.NotNil(t, copied)

	cmd, closed = code.click(youtubeAddControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = code.click(youtubeCodeCancelControl)
	assert.True(t, closed)
}

// TestYouTubeFormZones covers the zones of the form: each choice, label and field, and the
// buttons, which the clicks reach by their place in the focus order.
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
		{col: 8, row: youtubeNoneRow, want: youtubeNoneControl},
		{col: 8, row: youtubeCookiesRow + 1, want: youtubeCookiesControl},
		{col: 8, row: 10, want: youtubeBrowserControl},
		{col: 40, row: 9, want: youtubeProfileControl},
		{col: 8, row: youtubeGoogleRow, want: youtubeGoogleControl},
		{col: 8, row: 15, want: youtubeClientIDControl},
		{col: 40, row: 15, want: youtubeSecretControl},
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

	require.Equal(t, 15, dialogArea(80, 24).height)

	rig, _ := youtubeRig(t)
	drain(t, rig.model, rig.model.resize(80, 24))
	drain(t, rig.model, rig.model.openYouTube(youtube.ModeGoogle))

	plain := rig.model.frame().Plain()
	for _, text := range []string{
		"╭─ Add YouTube", "✓ yt-dlp", noAccountCopy, cookiesCopy, googleCopy, clientIDCopy, "Cancel    Add source",
		"╰──────────────────────────────────────────────────────────────╯",
	} {
		assert.Contains(t, plain, text)
	}

	pal := gofiPalette(t)
	code := canvas.New(plexWidth, 10, pal.base)
	drawFitted(code, &rect{col: 0, row: 0, width: plexWidth, height: 10}, youtubeCodeBoard(t), pal)

	for _, text := range []string{"Go to", "GQVQ-JKEC", "Waiting for approval", copyLinkCopy, "╰──"} {
		assert.Contains(t, code.Plain(), text)
	}
}

// TestYouTubeCodeWithoutLink covers the code step without a code, while Google is asked for one:
// the line names Google's own device page, no code box shows, and the status line says why.
func TestYouTubeCodeWithoutLink(t *testing.T) {
	t.Parallel()

	src := Source{Key: boardYouTubeKey, Name: youtubeDisplay}
	d := newYouTubeSignIn(t.Context(), newFakeYouTube(t), testRun(t), designNow, &src)

	pal := gofiPalette(t)
	cv := canvas.New(plexWidth, plexHeight, pal.base)
	d.draw(cv, &rect{col: 0, row: 0, width: plexWidth, height: plexHeight}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Sign in to YouTube")
	assert.Contains(t, plain, "Go to www.google.com/device and enter:")
	assert.Contains(t, plain, "◐ "+connectingCopy)
	assert.NotContains(t, plain, "╭───────────────────╮")

	plex := newPlexDialog(t.Context(), newFakePlex(t), testRun(t), designNow, "")
	require.Equal(t, plex.gaps(), d.gaps(), "the code step leaves out the Link Plex dialog's rows")
}
