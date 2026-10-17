// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestSubsonicDialogDraw covers the dialog drawn alone in the middle of the rows above the
// player matching its board cell for cell, the password masked and the Password field in the
// focus colors, with Add source in the accent fill.
func TestSubsonicDialogDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := dialogArea(120, 36)
	cv := canvas.New(area.Width, area.Height, pal.Base)
	box := layout.Rect{Col: 28, Row: 6, Width: subsonicWidth, Height: form.Height(subsonicFields)}

	subsonicBoard(t).Draw(cv, &area, pal)

	rows := strings.Split(cv.Plain(), "\n")
	got := make([]string, 0, box.Height)

	for _, row := range rows[box.Row : box.Row+box.Height] {
		got = append(got, string([]rune(row)[box.Col:box.Col+box.Width]))
	}

	assert.Equal(t, designtest.Region(t, "flow-add-navidrome-120x36.txt", &box), got)
	assert.NotContains(t, cv.Plain(), boardPassword)
	assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(31, 16), "the focused field's line")
	assert.Equal(t, pal.Style(theme.Accent, theme.SurfaceAlt, false), cv.StyleAt(44, 15), "the caret")
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(78, 20), "Add source")
}

// TestLoginStatus covers the status line of a login: the album count in the singular and
// plural, none when the server does not count, the API version for a server that names no
// software, and the failure.
func TestLoginStatus(t *testing.T) {
	t.Parallel()

	one := subsonic.Login{Software: subsonic.Software{Type: "gonic"}, Albums: 1}
	assert.Equal(t, "Connected · Gonic · 1 album", loginStatus(nil, &one).Text)

	unknown := subsonic.Login{Software: subsonic.Software{API: "1.16.1"}, Albums: subsonic.TotalUnknown}
	assert.Equal(t, "Connected · Subsonic API 1.16.1", loginStatus(nil, &unknown).Text)

	failed := loginStatus(subsonic.ErrBadURL, &one)
	assert.Equal(t, form.Status{Text: badURLCopy, Tone: form.ToneFailed}, failed)
}

// TestSubsonicPlainWarning covers the dim warning under the Server URL field of the Add
// Navidrome / Subsonic dialog: shown for plain http to a public name or address once the field
// loses focus, the field's line in its place while it has focus, and nothing for https, a
// private address or a local name.
func TestSubsonicPlainWarning(t *testing.T) {
	t.Parallel()

	dim := designtest.Palette(t).Style(theme.TextDim, theme.Surface, false)

	for address, want := range map[string]string{
		"http://music.example.com:4533": form.PlainWarningCopy,
		"http://203.0.113.7":            form.PlainWarningCopy,
		"https://music.example.com":     "",
		"http://192.168.1.5:4533":       "",
		"http://music.home.lan":         "",
	} {
		d := subsonicBoard(t)
		d.url = form.NewInput(address)

		text, paint := warningRow(t, d, subsonicWidth)
		assert.Equal(t, want, text, address)

		if want != "" {
			assert.Equal(t, dim, paint, "the warning is dim")
		}

		d.focus.At = subsonicURLControl

		text, _ = warningRow(t, d, subsonicWidth)
		assert.Equal(t, strings.Repeat(style.GlyphUnderline, subsonicWidth-dialog.Insets), text,
			"the field's line holds the row while it has focus, %s", address)
	}
}
