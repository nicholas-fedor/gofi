// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// TestDrawFlowDialogFits covers a dialog larger than its area being cut to the area, so its
// borders stay on the canvas.
func TestDrawFlowDialogFits(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(30, 8, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 30, Height: 8}

	box := drawFlowDialog(cv, &area, "Add Navidrome / Subsonic", subsonicWidth, formHeight(subsonicFields), pal)
	assert.Equal(t, area, box)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "╭─ Add Navidrome / Subsonic ─╮", rows[0])
	assert.True(t, strings.HasPrefix(rows[7], "╰"), rows[7])
}

// TestDrawFields covers a field without focus showing the end of text too long for its fill,
// and the field in focus showing the caret at its cursor with its line on the row below, and
// the text that ends at the cursor when it is too long.
func TestDrawFields(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(12, 2, pal.Base)
	place := layout.Rect{Col: 0, Row: 0, Width: 12, Height: 1}

	long := newTextField("https://music.home.lan")
	drawField(cv, &place, &long, pal)
	assert.Equal(t, []string{" …c.home.lan", "            "}, strings.Split(cv.Plain(), "\n"))

	cv = canvas.New(12, 2, pal.Base)
	short := newTextField("nick")
	short.cursorKey(keymap.Left)
	drawFocusedField(cv, &place, &short, pal)
	assert.Equal(t, " nic▏k      \n▔▔▔▔▔▔▔▔▔▔▔▔", cv.Plain())

	cv = canvas.New(12, 2, pal.Base)
	drawFocusedField(cv, &place, &long, pal)
	assert.Equal(t, " ….home.lan▏", strings.Split(cv.Plain(), "\n")[0])
}

// TestDrawButtons covers each kind of button's look, the focused one underlined, and a row of
// buttons split between the left and the right of its place.
func TestDrawButtons(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(30, 1, pal.Base)

	drawButtonRow(cv, &layout.Rect{Col: 0, Row: 0, Width: 30, Height: 1},
		[]button{{tag: formZone{index: 1}, label: "Test", kind: buttonSecondary, focused: true}},
		[]button{{label: "Cancel", kind: buttonPlain, focused: false}, {label: "Add", kind: buttonPrimary, focused: false}},
		pal)
	assert.Equal(t, " Test           Cancel    Add ", cv.Plain())

	assert.Equal(t, pal.Style(theme.Text, theme.SurfaceAlt, false), cv.StyleAt(0, 0))

	underlined := pal.Style(theme.Text, theme.SurfaceAlt, false)
	underlined.Underline = true
	assert.Equal(t, underlined, cv.StyleAt(1, 0), "the focused button underlines its label")
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(16, 0))
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(26, 0))
	assert.Equal(t, 6, buttonWidth("Test"))

	cv = canvas.New(6, 1, pal.Base)
	drawButton(cv, 0, 0, &button{label: "Odd", kind: 0, focused: false}, pal)
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(1, 0), "an unknown kind is plain")
}

// TestDrawStatus covers each tone's mark and color, the text cut to the width, and a blank
// status drawing nothing.
func TestDrawStatus(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	// tests lists each status with the line it draws and its mark's color.
	tests := []struct {
		name   string
		status flowStatus
		want   string
		tone   theme.Token
	}{
		{name: "busy", status: flowStatus{text: "Connecting…", tone: toneBusy}, want: "◐ Connecting…", tone: theme.Accent},
		{name: "done", status: flowStatus{text: "Connected", tone: toneDone}, want: "✓ Connected", tone: theme.Success},
		{
			name: "failed", status: failedStatus(errors.New("dial tcp: no route to the server")),
			want: "× Dial tcp: no…", tone: theme.Error,
		},
		{name: "warn", status: flowStatus{text: "no JS runtime", tone: toneWarn}, want: "▲ no JS runtime", tone: theme.Warning},
		{name: "blank", status: flowStatus{text: "", tone: toneNone}, want: "", tone: theme.Text},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(16, 1, pal.Base)
			drawStatus(cv, 0, 0, 15, &tt.status, pal)

			assert.Equal(t, tt.want, strings.TrimRight(cv.Plain(), " "))

			if tt.status.tone != toneNone {
				assert.Equal(t, pal.Style(tt.tone, theme.Surface, false), cv.StyleAt(0, 0))
			}
		})
	}
}

// TestFormHeight covers the height of a form dialog: seventeen rows for three fields, as the
// Add Navidrome / Subsonic board draws it.
func TestFormHeight(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 17, formHeight(3))
	assert.Equal(t, 14, formHeight(2))
}
