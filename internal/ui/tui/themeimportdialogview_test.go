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
)

// drawnThemeImport draws the Import theme dialog over the rows above the player at 120x36.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - []string: the rows as text.
func drawnThemeImport(t *testing.T, d *themeImportDialog) (*canvas.Canvas, []string) {
	t.Helper()

	area := dialogArea(120, 36)
	cv := canvas.New(area.Width, area.Height, designtest.Palette(t).Base)

	d.Draw(cv, &area, designtest.Palette(t))

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestThemeImportDraw covers the dialog as its board shows it: the file, its format, name and
// variant, its colors on their swatches, the status line and the colors adjusted, and before a
// file is read, none of the details.
func TestThemeImportDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv, rows := drawnThemeImport(t, themeImportBoard(t))

	for row, want := range map[int]string{
		5: "╭─ Import theme ─", 7: "File", 8: boardThemeFile + "▏", 11: "Format    Ghostty",
		12: "Name      Rosé Pine Moon", 13: "Variant   dark", 17: "✓ Readable · 2 colours adjusted for contrast", //nolint:misspell // The board spells it so.
		18: "text-dim 3.8 → 4.6:1 · error 4.1 → 4.7:1", 21: "Keep original",
	} {
		assert.Contains(t, rows[row], want, "row %d", row)
	}

	assert.Contains(t, rows[21], "Cancel    Import & apply")

	rose := boardImport(t).Adjusted
	assert.Equal(t, rose.Color(theme.Background), cv.StyleAt(27, 15).BG, "the first swatch")
	assert.Equal(t, rose.Color(theme.Text), cv.StyleAt(65, 15).BG, "the last swatch")
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, true), cv.StyleAt(37, 12), "the name is bold")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(29, 18))

	empty := newThemeImportDialog(&fakeThemeKeeper{}, testRun(t), nil)
	_, rows = drawnThemeImport(t, empty)
	assert.NotContains(t, strings.Join(rows, "\n"), "Format")
}

// TestThemeImportClick covers a click on the field focusing it, on Cancel closing the dialog,
// on Import & apply keeping the theme, and past the controls doing nothing.
func TestThemeImportClick(t *testing.T) {
	t.Parallel()

	d := themeImportBoard(t)
	d.focus.At = themeCancelControl

	cmd, closed := d.Click(themeFileControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, themeFileControl, d.focus.At)

	_, closed = d.Click(themeCancelControl)
	assert.True(t, closed)

	cmd, closed = d.Click(themeImportControl)
	assert.False(t, closed)
	require.NotNil(t, cmd)

	cmd, closed = d.Click(themeControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}
