// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// drawnSoundCloud draws the SoundCloud dialog over the area above the 120x36 player and returns
// the canvas and the dialog's box.
func drawnSoundCloud(t *testing.T, d *soundcloudDialog) (*canvas.Canvas, layout.Rect) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	box, ok := dialog.Box(cv)
	require.True(t, ok)

	return cv, box
}

// TestSoundCloudDialogDraw covers the form as its board draws it: 15 rows with no status line,
// the app's page in text-dim and the backend's redirect address, the client ID as typed and the
// client secret masked, and 17 rows once the status line says why the form was refused, with the
// buttons moved down by the line and its gap. The secret never shows.
func TestSoundCloudDialogDraw(t *testing.T) {
	t.Parallel()

	d := soundcloudFormDialog(t, newFakeSoundCloud(t))
	pal := designtest.Palette(t)

	cv, box := drawnSoundCloud(t, d)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 15, box.Height)
	assert.Equal(t, soundcloudWidth, box.Width)
	assert.Contains(t, rows[box.Row], "╭─ Add SoundCloud ─")
	assert.Contains(t, rows[box.Row+2], soundcloudAppCopy)
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(box.Col+dialog.Inset, box.Row+2))
	assert.Contains(t, rows[box.Row+3], "Redirect URI "+soundcloud.RedirectURI)
	assert.Contains(t, rows[box.Row+6], soundcloudtest.ClientID)
	assert.Contains(t, rows[box.Row+9], strings.Repeat(style.GlyphMask, len(soundcloudtest.ClientSecret))+style.GlyphCaret)
	assert.Contains(t, rows[box.Row+12], "Cancel    Add source")
	assert.Equal(t, []int{1, 4, 13}, d.Gaps())

	for _, row := range rows {
		assert.NotContains(t, row, soundcloudtest.ClientSecret)
	}

	d.status = form.Status{Text: wrongAppCopy, Tone: form.ToneFailed}

	cv, box = drawnSoundCloud(t, d)
	rows = strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 17, box.Height)
	assert.Contains(t, rows[box.Row+11], style.GlyphFailed+" "+wrongAppCopy)
	assert.Contains(t, rows[box.Row+14], "Add source")
	assert.Equal(t, []int{1, 4, 15}, d.Gaps())
}

// TestSoundCloudWaitDraw covers the wait as its board draws it: 13 rows with the sign-in page in
// the accent, bold and underlined, the status line, the empty address field in focus, and Copy
// link at the left and Cancel at the right, and the keys a click on each control presses.
func TestSoundCloudWaitDraw(t *testing.T) {
	t.Parallel()

	d, _ := startedDialog(t, newFakeSoundCloud(t))
	pal := designtest.Palette(t)

	cv, box := drawnSoundCloud(t, d)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 13, box.Height)
	assert.Contains(t, rows[box.Row+2], "Open secure.soundcloud.com/authorize and allow gofi.")

	link := pal.Style(theme.Accent, theme.Surface, true)
	link.Underline = true

	assert.Equal(t, link, cv.StyleAt(box.Col+dialog.Inset+len("Open "), box.Row+2))
	assert.Contains(t, rows[box.Row+4], style.GlyphLoading+" "+plexWaitingCopy)
	assert.Contains(t, rows[box.Row+6], pasteLabelCopy)
	assert.Contains(t, rows[box.Row+7], style.GlyphCaret)
	assert.Contains(t, rows[box.Row+10], "Copy link")
	assert.Contains(t, rows[box.Row+10], "Cancel  │")
	assert.Equal(t, []int{9, 1, 5, 11}, d.Gaps())

	cmd, closed := d.Click(soundcloudCopyControl)
	assert.NotNil(t, cmd, "a click on Copy link copies")
	assert.False(t, closed)

	cmd, closed = d.Click(soundcloudAddressControl)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on the field focuses it")
	assert.Equal(t, soundcloudAddressControl, d.focus.At)

	_, closed = d.Click(soundcloudWaitControls)
	assert.False(t, closed, "a place past the controls does nothing")

	_, closed = d.Click(soundcloudWaitCancelControl)
	assert.True(t, closed)
}
