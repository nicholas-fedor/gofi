// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeimport

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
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
func drawnThemeImport(t *testing.T, d *importTheme) (*canvas.Canvas, []string) {
	t.Helper()

	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, designtest.Palette(t).Base)

	d.Draw(cv, &area, designtest.Palette(t))

	return cv, strings.Split(designtest.CaretPlain(cv), "\n")
}

// TestDialogDraw covers the dialog as its board shows it:
//   - the file, with its format, name, and variant.
//   - its colors on their swatches.
//   - the status line and the colors adjusted.
//
// Before a file is read, none of the details show.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv, rows := drawnThemeImport(t, board(t))

	for row, want := range map[int]string{
		5: "╭─ Import theme ─", 7: "File", 8: settings.BoardThemeFile + "▏", 11: "Format    Ghostty",
		12: "Name      Rosé Pine Moon", 13: "Variant   dark", 17: "✓ Readable · 2 colours adjusted for contrast", //nolint:misspell // The board spells it so.
		18: "text-dim 3.8 → 4.6:1 · error 4.1 → 4.7:1", 21: "Keep original",
	} {
		assert.Contains(t, rows[row], want, "row %d", row)
	}

	assert.Contains(t, rows[21], "Cancel    Import & apply")

	rose := settings.ThemeImport(t).Adjusted
	assert.Equal(t, rose.Color(theme.Background), cv.StyleAt(27, 15).BG, "the first swatch")
	assert.Equal(t, rose.Color(theme.Text), cv.StyleAt(65, 15).BG, "the last swatch")
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, true), cv.StyleAt(37, 12), "the name is bold")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(29, 18))

	empty := newImportTheme(keeperDeps(t, settings.NewThemeFiles(nil)), nil)
	_, rows = drawnThemeImport(t, empty)
	assert.NotContains(t, strings.Join(rows, "\n"), "Format")
}

// TestReadStatus covers the status line of a theme that reads well as it is, one with a color
// adjusted, and one that stays hard to read.
func TestReadStatus(t *testing.T) {
	t.Parallel()

	imported := settings.ThemeImport(t)
	assert.Equal(t, form.Status{Text: "Readable · 2 colours adjusted for contrast", Tone: form.ToneDone}, readStatus(imported)) //nolint:misspell // The board spells it so.

	imported.Adjustments = imported.Adjustments[:1]
	assert.Equal(t, form.Status{Text: "Readable · 1 colour adjusted for contrast", Tone: form.ToneDone}, readStatus(imported)) //nolint:misspell // The board spells it so.

	imported.Adjustments = nil
	assert.Equal(t, form.Status{Text: status.ReadableCopy, Tone: form.ToneDone}, readStatus(imported))

	imported.Unmet = []theme.Rule{{FG: theme.Text, BG: theme.Background, Min: 7}}
	assert.Equal(t, form.Status{Text: "Hard to read · 1 pair below the contrast policy", Tone: form.ToneFailed}, readStatus(imported))
}

// TestDialogGapsAreBlank covers each row the dialog lists among its gaps being blank inside its
// border, before a file is read and as its board shows it. Leaving such a row out of a short area
// then loses nothing.
//
// The board's dialog gets there through the keys a user would give it. The file is named and read,
// with the field in focus.
func TestDialogGapsAreBlank(t *testing.T) {
	t.Parallel()

	read := newImportTheme(keeperDeps(t, settings.NewThemeFiles(settings.ThemeImport(t))), settings.BuiltinThemes(t))
	read.Paste(settings.BoardThemeFile)

	cmd, _ := read.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	_, _, ok := read.Land(cmd())
	require.True(t, ok)

	unread := newImportTheme(keeperDeps(t, settings.NewThemeFiles(nil)), nil)

	for name, shown := range map[string]*importTheme{"theme read": read, "theme unread": unread} {
		designtest.GapsBlank(t, name, shown)
	}
}
