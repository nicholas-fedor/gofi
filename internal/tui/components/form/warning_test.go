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
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawPlainWarning covers the dim warning under an address field, under the field at its
// place in the form.
func TestDrawPlainWarning(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rect := layout.Rect{Col: 0, Row: 0, Width: 40, Height: Height(3)}

	cv := canvas.New(40, Height(3), pal.Base)
	DrawPlainWarning(cv, &rect, 0, pal)
	assert.Equal(t, PlainWarningCopy, strings.TrimSpace(strings.Split(cv.Plain(), "\n")[plainWarningRow]))

	cv = canvas.New(40, Height(3), pal.Base)
	DrawPlainWarning(cv, &rect, 1, pal)
	assert.Equal(t, PlainWarningCopy, strings.TrimSpace(strings.Split(cv.Plain(), "\n")[plainWarningRow+Stride]),
		"the warning follows its field down the form")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(3, plainWarningRow+Stride))
}

// TestDrawUnchanged covers unchanged in text-dim inside an empty password field's fill.
func TestDrawUnchanged(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rect := layout.Rect{Col: 0, Row: 0, Width: 30, Height: Height(2)}
	cv := canvas.New(30, Height(2), pal.Base)

	DrawUnchanged(cv, &rect, 1, pal)

	row := Top + Stride + 1
	assert.Equal(t, UnchangedCopy, strings.TrimSpace(strings.Split(cv.Plain(), "\n")[row]))
	assert.Equal(t, pal.Style(theme.TextDim, theme.SurfaceAlt, false), cv.StyleAt(box.Inset+TextInset, row))
}
