// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawPlainWarning covers the dim warning under an address field, under the field at its
// place in the form, which follows the field down the form and to the right of a field it shares
// a row with.
func TestDrawPlainWarning(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rect := layout.Rect{Col: 0, Row: 0, Width: 60, Height: Height(3)}
	places := Places(&rect, []Field{
		{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: false},
		{Tag: nil, Input: nil, Label: "", Width: 20, Focused: false, Beside: false},
		{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: true},
	})

	cv := canvas.New(60, Height(3), pal.Base)
	DrawPlainWarning(cv, &places[0], pal)
	assert.Equal(t, PlainWarningCopy, strings.TrimSpace(strings.Split(cv.Plain(), "\n")[Top+plainWarningRow]))

	cv = canvas.New(60, Height(3), pal.Base)
	DrawPlainWarning(cv, &places[1], pal)

	row := Top + Stride + plainWarningRow
	assert.Equal(t, canvas.Fit(PlainWarningCopy, 20), strings.TrimSpace(strings.Split(cv.Plain(), "\n")[row]),
		"the warning fits its field's width")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(3, row))

	cv = canvas.New(60, Height(3), pal.Base)
	DrawPlainWarning(cv, &places[2], pal)
	line := strings.Split(cv.Plain(), "\n")[row]
	assert.Equal(t, places[1].Col+20+besideGap, places[2].Col)
	assert.Empty(t, strings.TrimSpace(line[:places[2].Col]), "the warning of a field beside another starts under it")
	assert.True(t, strings.HasPrefix(line[places[2].Col:], style.GlyphFailed))
}

// TestDrawUnchanged covers unchanged in text-dim inside an empty password field's fill, on the
// row of the field's place.
func TestDrawUnchanged(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rect := layout.Rect{Col: 0, Row: 0, Width: 30, Height: Height(2)}
	cv := canvas.New(30, Height(2), pal.Base)
	places := Places(&rect, []Field{
		{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: false},
		{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: false},
	})

	DrawUnchanged(cv, &places[1], pal)

	row := Top + Stride + 1
	assert.Equal(t, UnchangedCopy, strings.TrimSpace(strings.Split(cv.Plain(), "\n")[row]))
	assert.Equal(t, pal.Style(theme.TextDim, theme.SurfaceAlt, false), cv.StyleAt(box.Inset+TextInset, row))
}
