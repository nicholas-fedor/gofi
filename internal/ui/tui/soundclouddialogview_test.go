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
)

// drawnSoundCloud draws the SoundCloud dialog over the area above the 120x36 player and returns
// the canvas and the dialog's box.
func drawnSoundCloud(t *testing.T, d *soundcloudDialog) (*canvas.Canvas, rect) {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(120, 30, pal.base)
	d.draw(cv, &rect{col: 0, row: 0, width: 120, height: 30}, pal)

	box, ok := dialogBox(cv)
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
	pal := gofiPalette(t)

	cv, box := drawnSoundCloud(t, d)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 15, box.height)
	assert.Equal(t, soundcloudWidth, box.width)
	assert.Contains(t, rows[box.row], "╭─ Add SoundCloud ─")
	assert.Contains(t, rows[box.row+2], soundcloudAppCopy)
	assert.Equal(t, pal.style(theme.TextDim, theme.Surface, false), cv.StyleAt(box.col+dialogInset, box.row+2))
	assert.Contains(t, rows[box.row+3], "Redirect URI "+soundcloud.RedirectURI)
	assert.Contains(t, rows[box.row+6], soundcloudtest.ClientID)
	assert.Contains(t, rows[box.row+9], strings.Repeat(glyphMask, len(soundcloudtest.ClientSecret))+glyphCaret)
	assert.Contains(t, rows[box.row+12], "Cancel    Add source")
	assert.Equal(t, []int{1, 4, 13}, d.gaps())

	for _, row := range rows {
		assert.NotContains(t, row, soundcloudtest.ClientSecret)
	}

	d.status = flowStatus{text: wrongAppCopy, tone: toneFailed}

	cv, box = drawnSoundCloud(t, d)
	rows = strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 17, box.height)
	assert.Contains(t, rows[box.row+11], glyphFailed+" "+wrongAppCopy)
	assert.Contains(t, rows[box.row+14], "Add source")
	assert.Equal(t, []int{1, 4, 15}, d.gaps())
}

// TestSoundCloudWaitDraw covers the wait as its board draws it: 13 rows with the sign-in page in
// the accent, bold and underlined, the status line, the empty address field in focus, and Copy
// link at the left and Cancel at the right, and the keys a click on each control presses.
func TestSoundCloudWaitDraw(t *testing.T) {
	t.Parallel()

	d, _ := startedDialog(t, newFakeSoundCloud(t))
	pal := gofiPalette(t)

	cv, box := drawnSoundCloud(t, d)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 13, box.height)
	assert.Contains(t, rows[box.row+2], "Open secure.soundcloud.com/authorize and allow gofi.")

	link := pal.style(theme.Accent, theme.Surface, true)
	link.Underline = true

	assert.Equal(t, link, cv.StyleAt(box.col+dialogInset+len("Open "), box.row+2))
	assert.Contains(t, rows[box.row+4], glyphLoading+" "+plexWaitingCopy)
	assert.Contains(t, rows[box.row+6], pasteLabelCopy)
	assert.Contains(t, rows[box.row+7], glyphCaret)
	assert.Contains(t, rows[box.row+10], "Copy link")
	assert.Contains(t, rows[box.row+10], "Cancel  │")
	assert.Equal(t, []int{9, 1, 5, 11}, d.gaps())

	cmd, closed := d.click(soundcloudCopyControl)
	assert.NotNil(t, cmd, "a click on Copy link copies")
	assert.False(t, closed)

	cmd, closed = d.click(soundcloudAddressControl)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on the field focuses it")
	assert.Equal(t, soundcloudAddressControl, d.focus.at)

	_, closed = d.click(soundcloudWaitControls)
	assert.False(t, closed, "a place past the controls does nothing")

	_, closed = d.click(soundcloudWaitCancelControl)
	assert.True(t, closed)
}
