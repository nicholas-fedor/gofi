// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// drawer is a dialog that draws itself over an area.
type drawer interface {
	// draw draws the dialog in the middle of area.
	draw(cv *canvas.Canvas, area *rect, pal *palette)
}

// warningRow draws a dialog of width over the rows above the player at 120x36, and returns the
// row under its Server URL field and the style of the row's first cell inside the dialog.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - width: the dialog's width.
//
// Returns:
//   - string: the row's text inside the dialog, trimmed.
//   - canvas.Style: the style of its first cell.
func warningRow(t *testing.T, d drawer, width int) (string, canvas.Style) {
	t.Helper()

	pal := gofiPalette(t)
	area := dialogArea(120, 36)
	cv := canvas.New(area.width, area.height, pal.base)

	d.draw(cv, &area, pal)

	// Both dialogs are as tall as a form of three fields.
	col := (area.width-width)/halves + dialogInset
	row := (area.height-formHeight(subsonicFields))/halves + formTop + 2
	line := []rune(strings.Split(cv.Plain(), "\n")[row])

	return strings.TrimSpace(string(line[col : col+width-dialogInsets])), cv.StyleAt(col, row)
}

// TestSubsonicPlainWarning covers the dim warning under the Server URL field of the Add
// Navidrome / Subsonic dialog: shown for plain http to a public name or address once the field
// loses focus, the field's line in its place while it has focus, and nothing for https, a
// private address or a local name.
func TestSubsonicPlainWarning(t *testing.T) {
	t.Parallel()

	dim := gofiPalette(t).style(theme.TextDim, theme.Surface, false)

	for address, want := range map[string]string{
		"http://music.example.com:4533": plainWarningCopy,
		"http://203.0.113.7":            plainWarningCopy,
		"https://music.example.com":     "",
		"http://192.168.1.5:4533":       "",
		"http://music.home.lan":         "",
	} {
		d := subsonicBoard(t)
		d.url = newTextField(address)

		text, style := warningRow(t, d, subsonicWidth)
		assert.Equal(t, want, text, address)

		if want != "" {
			assert.Equal(t, dim, style, "the warning is dim")
		}

		d.focus.at = subsonicURLControl

		text, _ = warningRow(t, d, subsonicWidth)
		assert.Equal(t, strings.Repeat(glyphUnderline, subsonicWidth-dialogInsets), text,
			"the field's line holds the row while it has focus, %s", address)
	}
}

// TestJellyfinPlainWarning covers the same warning in both modes of the Add Jellyfin dialog.
func TestJellyfinPlainWarning(t *testing.T) {
	t.Parallel()

	d := jellyfinBoard(t)
	d.url = newTextField("http://jellyfin.example.com:8096")

	text, _ := warningRow(t, d, jellyfinWidth)
	assert.Equal(t, plainWarningCopy, text, "Quick Connect")

	d.withPassword, d.focus.at = true, jellyfinUserControl

	text, _ = warningRow(t, d, jellyfinWidth)
	assert.Equal(t, plainWarningCopy, text, "password")

	d.focus.at = jellyfinURLControl

	text, _ = warningRow(t, d, jellyfinWidth)
	assert.NotContains(t, text, plainWarningCopy, "the field has focus")

	d.url, d.focus.at = newTextField("http://10.0.0.5:8096"), jellyfinUserControl

	text, _ = warningRow(t, d, jellyfinWidth)
	assert.Empty(t, text, "a private address")
}
