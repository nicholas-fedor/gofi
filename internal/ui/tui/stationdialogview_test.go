// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// drawnStation draws a station dialog alone in the 120x30 area above the 120x36 board's player.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - []string: its plain rows.
func drawnStation(t *testing.T, d *stationDialog) (*canvas.Canvas, []string) {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestStationDialogDraw covers the Add station dialog: the Name and Stream URL fields across the
// box, the Genre and Country fields side by side, Cancel and Add station at the right, the box of
// [form.Height]'s three rows of fields, and a zone for each field and button.
func TestStationDialogDraw(t *testing.T) {
	t.Parallel()

	cv, rows := drawnStation(t, newStationDialog(newFakeSetup(), testRun(t)))
	text := strings.Join(rows, "\n")

	for _, want := range []string{
		"╭─ Add station ─", form.NameCopy, streamURLCopy, genreCopy + strings.Repeat(" ", 24) + countryCopy,
		"Cancel    Add station",
	} {
		assert.Contains(t, text, want)
	}

	assert.Len(t, strings.Split(strings.TrimSpace(text), "\n"), form.Height(stationFieldRows))

	tags := zoneTags(cv)
	for at := range stationFields + 2 {
		assert.Contains(t, tags, dialog.ControlZone{Index: at})
	}

	assert.NotContains(t, tags, dialog.ControlZone{Index: stationFields + 2})
}

// TestEditStationDialogDraw covers the Edit station dialog: its title, its fields filled in, and
// Remove at the left with Cancel and Save at the right.
func TestEditStationDialogDraw(t *testing.T) {
	t.Parallel()

	_, rows := drawnStation(t, editStationBoard(t))
	text := strings.Join(rows, "\n")

	assert.Contains(t, text, "╭─ Edit station ─")
	assert.Contains(t, text, "NTS Radio 1"+style.GlyphCaret)
	assert.Contains(t, text, "Eclectic"+strings.Repeat(" ", 32)+"UK")
	assert.Regexp(t, `│   Remove +Cancel    Save   │`, text)
}
