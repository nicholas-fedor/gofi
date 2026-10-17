// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// drawnKeyring draws the No keyring available dialog over the rows above the player at 120x36.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - []string: the frame's rows as text.
func drawnKeyring(t *testing.T, d *keyringDialog) (*canvas.Canvas, []string) {
	t.Helper()

	area := dialogArea(120, 36)
	cv := canvas.New(area.Width, area.Height, designtest.Palette(t).Base)

	d.Draw(cv, &area, designtest.Palette(t))

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestKeyringDraw covers the dialog as its board shows it: the status line, the choices with the
// one picked on the selection fill and the others' notes dimmed, and the buttons, and the
// choice moving the fill.
func TestKeyringDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := keyringBoard()
	cv, rows := drawnKeyring(t, d)

	for row, want := range map[int]string{
		6: "╭─ No keyring available ─", 8: "× No Secret Service on this session.",
		9: "Choose where to keep credentials:", 11: "● Encrypted file", 14: "○ Unlock a keyring, then retry",
		17: "○ Skip for now", 18: "Source stays disconnected", 21: "gofi doctor",
	} {
		assert.Contains(t, rows[row], want, "row %d", row)
	}

	assert.Contains(t, rows[21], "Continue")

	picked := pal.Style(theme.SelectionFg, theme.SelectionBg, false)
	assert.Equal(t, picked, cv.StyleAt(30, 12), "the picked note")
	assert.Equal(t, picked, cv.StyleAt(89, 11), "the fill spans the inside")
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(33, 11), "the picked name")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(33, 15), "a note not picked")
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, true), cv.StyleAt(33, 14), "a name not picked")

	d.Key(keymap.Down, "")

	cv, rows = drawnKeyring(t, d)
	assert.Contains(t, rows[14], "● Unlock a keyring, then retry")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(33, 12))
}

// TestKeyringClick covers a click on a choice picking it without closing the dialog, a click on
// Continue carrying out the choice, and a click past the controls doing nothing.
func TestKeyringClick(t *testing.T) {
	t.Parallel()

	d := keyringBoard()

	cmd, closed := d.Click(keyringSkipControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, keyringSkipControl, d.choice)

	cmd, closed = d.Click(keyringContinueControl)
	assert.True(t, closed)
	require.NotNil(t, cmd)

	picked, ok := cmd().(keyringPickedMsg)
	require.True(t, ok)
	assert.Equal(t, keyringSkipControl, picked.choice)

	cmd, closed = d.Click(keyringControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}
