// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// board returns the dialog its board shows. The server's address and user are filled in, and the
// twelve characters of the password are typed with the focus on it. A test connected to Navidrome
// 0.58 with 2,104 albums.
func board(t *testing.T) *Dialog {
	t.Helper()

	adder := accounts.NewSubsonic()
	d := New(deps(t, subsonicOver(t, adder)), kind.Subsonic())

	*d.inputs.Input(urlField) = form.NewInput("https://music.home.lan")
	*d.inputs.Input(userField) = form.NewInput("nick")
	d.inputs.Input(passwordField).Insert(designtest.BoardPassword)
	d.focus.At = d.Control(signin.FieldPassword)
	d.status = loginStatus(nil, &adder.Found)

	return d
}

// TestDraw covers the dialog drawn alone in the middle of the rows above the player, matching its
// board cell for cell. The password is masked and the Password field is in the focus colors. Add
// source is in the accent fill.
func TestDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d := board(t)
	rect := layout.Rect{Col: 28, Row: 6, Width: box.FormWidth, Height: form.Height(d.fields())}

	d.Draw(cv, &area, pal)

	rows := strings.Split(cv.Plain(), "\n")
	got := make([]string, 0, rect.Height)

	for _, row := range rows[rect.Row : rect.Row+rect.Height] {
		got = append(got, string([]rune(row)[rect.Col:rect.Col+rect.Width]))
	}

	assert.Equal(t, designtest.Region(t, "flow-add-navidrome-120x36.txt", &rect), got)
	assert.NotContains(t, cv.Plain(), designtest.BoardPassword)
	assert.Equal(t, pal.Style(theme.BorderFocus, theme.Surface, false), cv.StyleAt(31, 16), "the focused field's line")
	assert.Equal(t, pal.Style(theme.Accent, theme.SurfaceAlt, false), cv.StyleAt(44, 15), "the caret")
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(78, 20), "Add source")
	assert.Equal(t, form.Gaps(d.fields()), d.Gaps())
}

// TestDrawAPIKey covers the API key boards' dialogs, cell for cell: the add on the API key method
// with a 20-character key typed in and the focus on it, and the edit of an API-key source with the
// key reading unchanged. Both keep the password method's height and show Use password after Test.
func TestDrawAPIKey(t *testing.T) {
	t.Parallel()

	adder := accounts.NewSubsonic()
	add := New(deps(t, subsonicOver(t, adder)), kind.Subsonic())
	*add.inputs.Input(urlField) = form.NewInput("https://music.home.lan")
	add.pressLeft(switchControl)
	add.inputs.Input(signin.FieldAPIKey).Insert(strings.Repeat("k", 20))
	add.status = loginStatus(nil, &adder.Found)

	edit := newEdit(deps(t, nil), kind.Subsonic(), keyServer())

	for _, tt := range []struct {
		d     *Dialog
		board string
		row   int
	}{
		{add, "flow-add-navidrome-120x36-api-key.txt", 6},
		{edit, "flow-edit-navidrome-120x36-api-key.txt", 5},
	} {
		pal := designtest.Palette(t)
		area := designtest.DialogArea()
		cv := canvas.New(area.Width, area.Height, pal.Base)
		rect := layout.Rect{Col: 28, Row: tt.row, Width: box.FormWidth, Height: form.Height(tt.d.rows())}

		tt.d.Draw(cv, &area, pal)

		rows := strings.Split(cv.Plain(), "\n")
		got := make([]string, 0, rect.Height)

		for _, row := range rows[rect.Row : rect.Row+rect.Height] {
			got = append(got, string([]rune(row)[rect.Col:rect.Col+rect.Width]))
		}

		assert.Equal(t, designtest.Region(t, tt.board, &rect), got, tt.board)
	}
}

// TestLoginStatus covers the status line of a login: the server's summary with the album count
// in the singular and plural, none when the server does not count, and the failure.
func TestLoginStatus(t *testing.T) {
	t.Parallel()

	one := signin.Result{Summary: "Gonic", Albums: 1}
	assert.Equal(t, "Connected · Gonic · 1 album", loginStatus(nil, &one).Text)

	many := signin.Result{Summary: "Gonic", Albums: 2104}
	assert.Equal(t, "Connected · Gonic · 2,104 albums", loginStatus(nil, &many).Text)

	unknown := signin.Result{Summary: "Subsonic API 1.16.1", Albums: signin.UnknownCount}
	assert.Equal(t, "Connected · Subsonic API 1.16.1", loginStatus(nil, &unknown).Text)

	failed := loginStatus(api.ErrBadURL, &one)
	assert.Equal(t, form.Status{Text: "The server URL starts with http:// or https://", Tone: form.ToneFailed}, failed)
}

// TestPlainWarning covers the dim warning under the Server URL field. It shows for plain http to
// a public name or address once the field loses focus. While the field has focus, the field's
// line shows in its place. Nothing shows for https, a private address or a local name.
func TestPlainWarning(t *testing.T) {
	t.Parallel()

	dim := designtest.Palette(t).Style(theme.TextDim, theme.Surface, false)

	for address, want := range map[string]string{
		"http://music.example.com:4533": form.PlainWarningCopy,
		"http://203.0.113.7":            form.PlainWarningCopy,
		"https://music.example.com":     "",
		"http://192.168.1.5:4533":       "",
		"http://music.home.lan":         "",
	} {
		d := board(t)
		*d.inputs.Input(urlField) = form.NewInput(address)

		text, paint := designtest.WarningRow(t, d, box.FormWidth, d.fields())
		assert.Equal(t, want, text, address)

		if want != "" {
			assert.Equal(t, dim, paint, "the warning is dim")
		}

		d.focus.At = d.Control(signin.FieldURL)

		text, _ = designtest.WarningRow(t, d, box.FormWidth, d.fields())
		assert.Equal(t, strings.Repeat(style.GlyphUnderline, box.FormWidth-box.Insets), text,
			"the field's line holds the row while it has focus, %s", address)
	}
}

// TestEditDraw covers what the dialog draws besides its board: a password typed in shows masked
// in place of unchanged, and a plain http address outside a private network gets its warning
// under the Server URL once the field loses focus.
func TestEditDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := editDialog(t, nil)
	*d.inputs.Input(urlField) = form.NewInput("http://music.example.com")
	d.inputs.Input(passwordField).Insert("abc")

	cv := canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "Edit Navidrome")
	assert.Contains(t, plain, "•••")
	assert.NotContains(t, plain, form.UnchangedCopy)
	assert.Contains(t, plain, strings.TrimSpace(form.PlainWarningCopy))
}

// TestEditDrawUnchanged covers an edit's empty password away from the focus, which reads
// unchanged, and the same password in focus, which does not.
func TestEditDrawUnchanged(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := editDialog(t, nil)

	cv := canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)
	assert.Contains(t, cv.Plain(), form.UnchangedCopy)

	d.focus.At = d.Control(signin.FieldPassword)

	cv = canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)
	assert.NotContains(t, cv.Plain(), form.UnchangedCopy)
}

// TestRenameDraw covers SoundCloud's Edit dialog. It is titled Edit and the source's name, with
// its Name field alone. Cancel and Save show at the right with nothing at the left.
func TestRenameDraw(t *testing.T) {
	t.Parallel()

	d := newEdit(deps(t, soundcloudOver(t, newSoundCloud(t))), kind.SoundCloud(), boardSoundCloud())

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Edit SoundCloud ─")
	assert.Contains(t, plain, form.NameCopy)
	assert.Contains(t, plain, "Cancel    Save")
	assert.NotContains(t, plain, signindialog.ClientIDCopy)
	assert.Equal(t, form.Gaps(1), d.Gaps())
}
