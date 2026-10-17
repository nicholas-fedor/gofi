// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// drawnImport draws the Import dialog alone in the 120x30 area above the 120x36 board's player.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - []string: its plain rows.
func drawnImport(t *testing.T, d *importDialog) (*canvas.Canvas, []string) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestImportDraw covers the stations as the board draws them: a filled box in the accent for a
// checked station and an empty one in text-dim for the rest, the names of the stations listed
// already in text-dim, the stream URLs cut to their column, and the cursor in the selection
// colors while the stations have focus.
func TestImportDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d, _ := readBoardPlaylist(t)
	d.pos.Cursor = 1

	cv, rows := drawnImport(t, d)
	first := 5 + importListTop

	assert.Contains(t, rows[first], style.GlyphChecked+" SomaFM · Secret Agent")
	assert.Contains(t, rows[first], "https://ice1.somafm.com/secretagen…")
	assert.Contains(t, rows[first+4], style.GlyphUnchecked+" SomaFM · Groove Salad")

	box := 24 + dialog.Inset
	assert.Equal(t, pal.Style(theme.Accent, theme.Surface, false), cv.StyleAt(box, first))
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(box, first+4))
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(box+importNameInset, first+4))
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(box+importNameInset, first+1))

	d.focus.At = importFileControl
	cv, _ = drawnImport(t, d)
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(box+importNameInset, first+1),
		"the cursor shows only while the stations have focus")
}

// TestImportScrolls covers a playlist longer than the rows the dialog shows scrolling with the
// cursor.
func TestImportScrolls(t *testing.T) {
	t.Parallel()

	d := newImportDialog(newFakeEditor(), testRun(t), nil)

	long := make([]stations.Entry, 0, 10)
	for i := range 10 {
		long = append(long, stations.Entry{Name: fmt.Sprintf("Station %d", i), URL: "https://radio.example/" + strconv.Itoa(i)})
	}

	d.read(long)
	assert.Equal(t, form.Status{Text: "10 stations", Tone: form.ToneDone}, d.status)

	d.Key("G", "G")

	_, rows := drawnImport(t, d)
	text := strings.Join(rows, "\n")

	require.Contains(t, text, "Station 9")
	assert.NotContains(t, text, "Station 3")
}
