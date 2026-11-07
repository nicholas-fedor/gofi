// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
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
func drawnStation(t *testing.T, d *Dialog) (*canvas.Canvas, []string) {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	return cv, strings.Split(cv.Plain(), "\n")
}

// TestDialogDraw covers the Add station dialog:
//   - the Name and Stream URL fields across the box.
//   - the Genre and Country fields side by side.
//   - Cancel and Add station at the right.
//   - the box of [form.Height]'s three rows of fields.
//   - a zone for each field and button.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	cv, rows := drawnStation(t, New(deps(t, radio.NewStations())))
	text := strings.Join(rows, "\n")

	for _, want := range []string{
		"╭─ Add station ─", form.NameCopy, streamURLCopy, genreCopy + strings.Repeat(" ", 24) + countryCopy,
		"Cancel    Add station",
	} {
		assert.Contains(t, text, want)
	}

	assert.Len(t, strings.Split(strings.TrimSpace(text), "\n"), form.Height(fieldRows))

	tags := zoneTags(cv)
	for at := range Fields + 2 {
		assert.Contains(t, tags, dialog.ControlZone{Index: at})
	}

	assert.NotContains(t, tags, dialog.ControlZone{Index: Fields + 2})
}

// TestEditDraw covers the Edit station dialog with its title and its fields filled in. Remove
// sits at the left, with Cancel and Save at the right.
func TestEditDraw(t *testing.T) {
	t.Parallel()

	station := ntsRadio()
	station.URL = "https://stream-relay-geo.ntslive.net/stream"

	_, rows := drawnStation(t, NewEdit(deps(t, radio.NewStations()), &station))
	text := strings.Join(rows, "\n")

	assert.Contains(t, text, "╭─ Edit station ─")
	assert.Contains(t, text, "NTS Radio 1"+style.GlyphCaret)
	assert.Contains(t, text, "Eclectic"+strings.Repeat(" ", 32)+"UK")
	assert.Regexp(t, `│   Remove +Cancel    Save   │`, text)
}
