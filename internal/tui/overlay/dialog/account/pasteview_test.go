// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// drawnBox draws the dialog over the area above the 120x36 player and returns the canvas and the
// dialog's box.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - layout.Rect: the box.
func drawnBox(t *testing.T, d *Dialog) (*canvas.Canvas, layout.Rect) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	rect, ok := box.Drawn(cv)
	require.True(t, ok)

	return cv, rect
}

// TestDrawHeader covers SoundCloud's form as its board draws it.
//
// It has 15 rows with no status line, or 17 once the status line says why the form was refused,
// with the buttons moved down by the line and its gap. It shows the app's page in text-dim and the
// backend's redirect address, the client ID as typed, and the client secret masked. The secret
// never shows.
func TestDrawHeader(t *testing.T) {
	t.Parallel()

	d := soundcloudForm(t, newSoundCloud(t))
	pal := designtest.Palette(t)

	cv, rect := drawnBox(t, d)
	rows := strings.Split(designtest.CaretPlain(cv), "\n")

	assert.Equal(t, 15, rect.Height)
	assert.Equal(t, named(t, gofiaccounts.KindSoundCloud).Width, rect.Width)
	assert.Contains(t, rows[rect.Row], "╭─ Add SoundCloud ─")
	assert.Contains(t, rows[rect.Row+2], "Your own app from soundcloud.com/you/apps.")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(rect.Col+box.Inset, rect.Row+2))
	assert.Contains(t, rows[rect.Row+3], "Redirect URI "+auth.RedirectURI)
	assert.Contains(t, rows[rect.Row+6], soundcloudtest.ClientID)
	assert.Contains(t, rows[rect.Row+9], strings.Repeat(style.GlyphMask, len(soundcloudtest.ClientSecret))+designtest.CaretMark)
	assert.Contains(t, rows[rect.Row+12], "Cancel    Add source")
	assert.Equal(t, []int{1, 4, 13}, d.Gaps())

	for _, row := range rows {
		assert.NotContains(t, row, soundcloudtest.ClientSecret)
	}

	d.status = form.Status{Text: "Wrong client ID or client secret", Tone: form.ToneFailed}

	cv, rect = drawnBox(t, d)
	rows = strings.Split(cv.Plain(), "\n")

	assert.Equal(t, 17, rect.Height)
	assert.Contains(t, rows[rect.Row+11], style.GlyphFailed+" "+"Wrong client ID or client secret")
	assert.Contains(t, rows[rect.Row+14], "Add source")
	assert.Equal(t, []int{1, 4, 15}, d.Gaps())
}

// TestDrawPaste covers the wait for the browser as its board draws it.
//
// It has 13 rows. The sign-in page is in the accent in bold and underlined. It shows the status
// line and the empty address field in focus, with Copy link at the left and Cancel at the right. It
// also covers what a click on each control does.
func TestDrawPaste(t *testing.T) {
	t.Parallel()

	d, _ := soundcloudStarted(t, newSoundCloud(t))
	pal := designtest.Palette(t)

	cv, rect := drawnBox(t, d)
	rows := strings.Split(designtest.CaretPlain(cv), "\n")

	assert.Equal(t, 13, rect.Height)
	assert.Contains(t, rows[rect.Row+2], "Open secure.soundcloud.com/authorize and allow gofi.")

	link := pal.Style(theme.Accent, theme.Surface, true)
	link.Underline = true

	assert.Equal(t, link, cv.StyleAt(rect.Col+box.Inset+len("Open "), rect.Row+2))
	assert.Contains(t, rows[rect.Row+4], style.GlyphLoading+" "+signindialog.WaitingCopy)
	assert.Contains(t, rows[rect.Row+6], "Or paste the address your browser opened")
	assert.Contains(t, rows[rect.Row+7], designtest.CaretMark)
	assert.Contains(t, rows[rect.Row+10], "Copy link")
	assert.Contains(t, rows[rect.Row+10], "Cancel  │")
	assert.Equal(t, []int{9, 1, 5, 11}, d.Gaps())

	cmd, closed := d.Click(d.control(copyControl))
	assert.NotNil(t, cmd, "a click on Copy link copies")
	assert.False(t, closed)

	cmd, closed = d.Click(d.control(pasteControl))
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on the field focuses it")
	assert.Equal(t, 0, d.focus.At)

	_, closed = d.Click(d.controls())
	assert.False(t, closed, "a place past the controls does nothing")

	_, closed = d.Click(d.control(cancelControl))
	assert.True(t, closed)
}
