// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestDrawPlainWarning covers the dim warning under an address field: shown for plain http to a
// public name, under the field at its place in the form, and left out for https and for a
// private address.
func TestDrawPlainWarning(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	box := layout.Rect{Col: 0, Row: 0, Width: 40, Height: Height(3)}

	// tests lists each address with whether it warns.
	tests := []struct {
		// name names the case.
		name string
		// url is the address.
		url string
		// warns reports whether the warning shows.
		warns bool
	}{
		{name: "plain public", url: "http://music.example.org", warns: true},
		{name: "https", url: "https://music.example.org", warns: false},
		{name: "private", url: "http://192.168.1.4:4533", warns: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			url := NewInput(tt.url)

			cv := canvas.New(40, Height(3), pal.Base)
			DrawPlainWarning(cv, &box, &url, pal)
			first := strings.TrimSpace(strings.Split(cv.Plain(), "\n")[plainWarningRow])

			cv = canvas.New(40, Height(3), pal.Base)
			DrawPlainWarningAt(cv, &box, &url, 1, pal)
			second := strings.TrimSpace(strings.Split(cv.Plain(), "\n")[plainWarningRow+Stride])

			if !tt.warns {
				assert.Empty(t, first)
				assert.Empty(t, second)

				return
			}

			assert.Equal(t, PlainWarningCopy, first)
			assert.Equal(t, PlainWarningCopy, second, "the warning follows its field down the form")
			assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(3, plainWarningRow+Stride))
		})
	}
}

// TestDrawUnchanged covers unchanged in text-dim inside an empty password field's fill.
func TestDrawUnchanged(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	box := layout.Rect{Col: 0, Row: 0, Width: 30, Height: Height(2)}
	cv := canvas.New(30, Height(2), pal.Base)

	DrawUnchanged(cv, &box, 1, pal)

	row := Top + Stride + 1
	assert.Equal(t, UnchangedCopy, strings.TrimSpace(strings.Split(cv.Plain(), "\n")[row]))
	assert.Equal(t, pal.Style(theme.TextDim, theme.SurfaceAlt, false), cv.StyleAt(dialog.Inset+TextInset, row))
}
