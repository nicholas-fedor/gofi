// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestDialogDraw covers the stations as the board draws them:
//   - a filled box in the accent for a checked station and an empty one in text-dim for the
//     rest.
//   - the names of the stations listed already in text-dim.
//   - the stream URLs cut to their column.
//   - the cursor in the selection colors while the stations have focus.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d, _ := readBoardPlaylist(t)
	d.pos.Cursor = 1

	cv, rows := drawnImport(t, d)
	first := 5 + listTop

	assert.Contains(t, rows[first], style.GlyphChecked+" SomaFM · Secret Agent")
	assert.Contains(t, rows[first], "https://ice1.somafm.com/secretagen…")
	assert.Contains(t, rows[first+4], style.GlyphUnchecked+" SomaFM · Groove Salad")

	rect := 24 + box.Inset
	assert.Equal(t, pal.Style(theme.Accent, theme.Surface, false), cv.StyleAt(rect, first))
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(rect, first+4))
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(rect+nameInset, first+4))
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(rect+nameInset, first+1))

	d.focus.At = fileControl
	cv, _ = drawnImport(t, d)
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(rect+nameInset, first+1),
		"the cursor shows only while the stations have focus")
}

// TestDialogDrawScrolls covers a playlist longer than the rows the dialog shows scrolling with the
// cursor.
func TestDialogDrawScrolls(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, radio.NewStations()), nil)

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
