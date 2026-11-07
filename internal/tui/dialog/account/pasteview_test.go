// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/widget/dialog"
)

// drawnBox draws the dialog over the area above the 120x36 player and returns the canvas and the
// dialog's box.
func drawnBox(t *testing.T, d *Dialog) (*canvas.Canvas, layout.Rect) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	box, ok := dialog.Box(cv)
	require.True(t, ok)

	return cv, box
}

// TestDrawHeader covers SoundCloud's form as its board draws it. It has 15 rows with no status
// line. It shows the app's page in text-dim and the backend's redirect address, the client ID as
// typed and the client secret masked. Once the status line says why the form was refused, it has
// 17 rows, with the buttons moved down by the line and its gap. The secret never shows.
func TestDrawHeader(t *testing.T) {
	t.Parallel()

	d := soundcloudForm(t, newSoundCloud(t))
	pal := designtest.Palette(t)

	cv, box := drawnBox(t, d)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 15, box.Height)
	assert.Equal(t, soundCloudWidth, box.Width)
	assert.Contains(t, rows[box.Row], "╭─ Add SoundCloud ─")
	assert.Contains(t, rows[box.Row+2], appCopy)
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(box.Col+dialog.Inset, box.Row+2))
	assert.Contains(t, rows[box.Row+3], "Redirect URI "+soundcloudkind.RedirectURI)
	assert.Contains(t, rows[box.Row+6], soundcloudtest.ClientID)
	assert.Contains(t, rows[box.Row+9], strings.Repeat(style.GlyphMask, len(soundcloudtest.ClientSecret))+style.GlyphCaret)
	assert.Contains(t, rows[box.Row+12], "Cancel    Add source")
	assert.Equal(t, []int{1, 4, 13}, d.Gaps())

	for _, row := range rows {
		assert.NotContains(t, row, soundcloudtest.ClientSecret)
	}

	d.status = form.Status{Text: wrongAppCopy, Tone: form.ToneFailed}

	cv, box = drawnBox(t, d)
	rows = strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 17, box.Height)
	assert.Contains(t, rows[box.Row+11], style.GlyphFailed+" "+wrongAppCopy)
	assert.Contains(t, rows[box.Row+14], "Add source")
	assert.Equal(t, []int{1, 4, 15}, d.Gaps())
}

// TestDrawPaste covers the wait for the browser as its board draws it. It has 13 rows with the
// sign-in page in the accent, bold and underlined. It shows the status line and the empty address
// field in focus, with Copy link at the left and Cancel at the right. It also covers what a click
// on each control does.
func TestDrawPaste(t *testing.T) {
	t.Parallel()

	d, _ := soundcloudStarted(t, newSoundCloud(t))
	pal := designtest.Palette(t)

	cv, box := drawnBox(t, d)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 13, box.Height)
	assert.Contains(t, rows[box.Row+2], "Open secure.soundcloud.com/authorize and allow gofi.")

	link := pal.Style(theme.Accent, theme.Surface, true)
	link.Underline = true

	assert.Equal(t, link, cv.StyleAt(box.Col+dialog.Inset+len("Open "), box.Row+2))
	assert.Contains(t, rows[box.Row+4], style.GlyphLoading+" "+signindialog.WaitingCopy)
	assert.Contains(t, rows[box.Row+6], soundCloudPasteCopy)
	assert.Contains(t, rows[box.Row+7], style.GlyphCaret)
	assert.Contains(t, rows[box.Row+10], "Copy link")
	assert.Contains(t, rows[box.Row+10], "Cancel  │")
	assert.Equal(t, []int{9, 1, 5, 11}, d.Gaps())

	cmd, closed := d.Click(d.Control(CopyControl))
	assert.NotNil(t, cmd, "a click on Copy link copies")
	assert.False(t, closed)

	cmd, closed = d.Click(d.Control(PasteControl))
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on the field focuses it")
	assert.Equal(t, 0, d.focus.At)

	_, closed = d.Click(d.controls())
	assert.False(t, closed, "a place past the controls does nothing")

	_, closed = d.Click(d.Control(CancelControl))
	assert.True(t, closed)
}
