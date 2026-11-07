// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// buttonTag is the tag the tests give a button.
type buttonTag struct {
	// index is the button's place in the focus order.
	index int
}

// TestDrawButtons covers each kind of button's look, with the focused one underlined. It also
// covers a row of buttons split between the left and the right of its place.
func TestDrawButtons(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(30, 1, pal.Base)

	DrawButtonRow(cv, &layout.Rect{Col: 0, Row: 0, Width: 30, Height: 1},
		[]Button{{Tag: buttonTag{index: 1}, Label: "Test", Kind: ButtonSecondary, Focused: true}},
		[]Button{{Label: "Cancel", Kind: ButtonPlain, Focused: false}, {Label: "Add", Kind: ButtonPrimary, Focused: false}},
		pal)
	assert.Equal(t, " Test           Cancel    Add ", cv.Plain())

	assert.Equal(t, pal.Style(theme.Text, theme.SurfaceAlt, false), cv.StyleAt(0, 0))

	underlined := pal.Style(theme.Text, theme.SurfaceAlt, false)
	underlined.Underline = true
	assert.Equal(t, underlined, cv.StyleAt(1, 0), "the focused button underlines its label")
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(16, 0))
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(26, 0))
	assert.Equal(t, 6, ButtonWidth("Test"))

	tag, ok := cv.Zones().At(2, 0)
	assert.True(t, ok)
	assert.Equal(t, buttonTag{index: 1}, tag.Tag, "a button with a tag takes clicks")

	cv = canvas.New(6, 1, pal.Base)
	drawButton(cv, 0, 0, &Button{Label: "Odd", Kind: 0, Focused: false}, pal)
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(1, 0), "an unknown kind is plain")
}
