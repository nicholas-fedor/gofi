// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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
func drawnKeyring(t *testing.T, d *noKeyring[string]) (*canvas.Canvas, []string) {
	t.Helper()

	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, designtest.Palette(t).Base)

	d.Draw(cv, &area, designtest.Palette(t))

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestDialogDraw covers the dialog as its board shows it, with the status line, the choices and
// the buttons. The choice picked is on the selection fill, and the others' notes are dimmed.
// Picking another choice moves the fill.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := board()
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

// TestDialogGaps covers the dialog's blank rows, in this order:
//   - one of the two above the buttons.
//   - the one below the top border.
//   - the one after the line that asks to choose.
//   - the other above the buttons.
//   - the ones between the choices.
//   - the one below the buttons.
func TestDialogGaps(t *testing.T) {
	t.Parallel()

	buttons := boxHeight - form.ButtonsToBottom - 1

	assert.Equal(t, []int{buttons - 1, 1, chooseRow + 1, 13, 7, 10, buttons + 1}, board().Gaps())
}

// TestDialogGapsAreBlank covers each row the dialog lists among its gaps being blank inside its
// border, as its board shows it and with the focus on Continue and the encrypted file still
// chosen, as shift+tab leaves it.
//
// Leaving such a row out of a short area then loses nothing.
func TestDialogGapsAreBlank(t *testing.T) {
	t.Parallel()

	onContinue := board()
	onContinue.Key(keymap.PrevFocus, "")

	for name, shown := range map[string]*noKeyring[string]{"keyring": board(), "keyring on continue": onContinue} {
		designtest.GapsBlank(t, name, shown)
	}
}
