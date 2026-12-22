// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// plainWarning is the warning under a server address that sends credentials unencrypted.
const plainWarning = "× Not encrypted · use https"

// board returns the dialog its board shows. The server's address and user are filled in, and the
// twelve characters of the password are typed with the focus on it. A test connected to Navidrome
// 0.58 with 2,104 albums.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Dialog: the dialog.
func board(t *testing.T) *Dialog {
	t.Helper()

	adder := accounts.NewSubsonic()
	d := New(deps(t, subsonicOver(t, adder)), named(t, gofiaccounts.KindSubsonic))

	*d.inputs.Input(urlField) = form.NewInput("https://music.home.lan")
	*d.inputs.Input(userField) = form.NewInput("nick")
	d.inputs.Input(passwordField).Insert(designtest.BoardPassword)
	d.focus.At = d.control(signin.FieldPassword)
	d.status = loginStatus(nil, &adder.Found)

	return d
}

// TestDraw covers the dialog drawn alone in the middle of the rows above the player, matching its
// board cell for cell. The password is masked, the Password field is in the focus colors, and Add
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
	caret, ok := cv.Caret()
	assert.True(t, ok)
	assert.Equal(t, canvas.Caret{Col: 44, Row: 15}, caret, "the focused field holds the caret")
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(78, 20), "Add source")
	assert.Equal(t, form.Gaps(d.fields()), d.Gaps())
}

// TestDrawAPIKey covers the API key boards' dialogs, cell for cell.
//
// One is the add on the API key method with a 20-character key typed in and the focus on it. The
// other is the edit of an API-key source with the key reading unchanged. Both keep the password
// method's height and show Use password after Test.
func TestDrawAPIKey(t *testing.T) {
	t.Parallel()

	adder := accounts.NewSubsonic()
	add := New(deps(t, subsonicOver(t, adder)), named(t, gofiaccounts.KindSubsonic))
	*add.inputs.Input(urlField) = form.NewInput("https://music.home.lan")
	add.pressLeft(switchControl)
	add.inputs.Input(signin.FieldAPIKey).Insert(strings.Repeat("k", 20))
	add.status = loginStatus(nil, &adder.Found)

	edit := newEdit(deps(t, nil), named(t, gofiaccounts.KindSubsonic), keyServer())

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

// TestLoginStatus covers the status line of a login. It has the server's summary with the album
// count in the singular and plural, and no count when the server does not count. It also covers the
// failure.
func TestLoginStatus(t *testing.T) {
	t.Parallel()

	one := signin.Result{Summary: "Gonic", Albums: 1}
	assert.Equal(t, "Connected · Gonic · 1 album", loginStatus(nil, &one).Text)

	many := signin.Result{Summary: "Gonic", Albums: 2104}
	assert.Equal(t, "Connected · Gonic · 2,104 albums", loginStatus(nil, &many).Text)

	unknown := signin.Result{Summary: "Subsonic API 1.16.1", Albums: signin.UnknownCount}
	assert.Equal(t, "Connected · Subsonic API 1.16.1", loginStatus(nil, &unknown).Text)

	failed := loginStatus(gofiaccounts.ErrBadURL, &one)
	assert.Equal(t, form.Status{Text: "The server URL starts with http:// or https://", Tone: form.ToneFailed}, failed)
}

// TestPlainWarning covers the dim warning under the Server URL field. It shows for plain http to
// a public name or address once the field loses focus. While the field has focus, the field's
// line shows in its place. The dialog shows none for https, a private address, or a local name.
func TestPlainWarning(t *testing.T) {
	t.Parallel()

	dim := designtest.Palette(t).Style(theme.TextDim, theme.Surface, false)

	for address, want := range map[string]string{
		"http://music.example.com:4533": plainWarning,
		"http://203.0.113.7":            plainWarning,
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

		d.focus.At = d.control(signin.FieldURL)

		text, _ = designtest.WarningRow(t, d, box.FormWidth, d.fields())
		assert.Equal(t, strings.Repeat(style.GlyphUnderline, box.FormWidth-box.Insets), text,
			"the field's line holds the row while it has focus, %s", address)
	}
}

// TestEditDraw covers what the dialog draws besides its board. A password typed in shows masked in
// place of unchanged. A plain http address outside a private network gets its warning under the
// Server URL once the field loses focus.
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
	assert.Contains(t, plain, plainWarning)
}

// TestEditDrawUnchanged covers an edit's empty password away from the focus and the same password
// in focus, which does not.
func TestEditDrawUnchanged(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := editDialog(t, nil)

	cv := canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)
	assert.Contains(t, cv.Plain(), form.UnchangedCopy)

	d.focus.At = d.control(signin.FieldPassword)

	cv = canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)
	assert.NotContains(t, cv.Plain(), form.UnchangedCopy)
}

// TestRenameDraw covers SoundCloud's Edit dialog. It is titled Edit and the source's name, with its
// Name field alone. Cancel and Save show at the right with nothing at the left.
func TestRenameDraw(t *testing.T) {
	t.Parallel()

	d := newEdit(deps(t, soundcloudOver(t, newSoundCloud(t))), named(t, gofiaccounts.KindSoundCloud), boardSoundCloud())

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

// TestDialogGapsAreBlank covers the rows the dialog lists among its gaps, which are blank inside
// its border in each of its states.
//
// Leaving such a row out of a short area then loses nothing. The states cover these:
//   - the fields and buttons in focus.
//   - a warning under the address.
//   - details read.
//   - both modes of Add Jellyfin.
//   - both phases of Link Plex.
func TestDialogGapsAreBlank(t *testing.T) {
	t.Parallel()

	password := jellyfinBoard(t)
	password.Key(keymap.Enter, "")

	for name, shown := range map[string]*Dialog{
		"subsonic":                subsonicWith(t, "https://music.home.lan", signin.FieldPassword),
		"subsonic with a warning": subsonicWith(t, "http://music.example.org", signin.FieldUser),
		"subsonic on the address": subsonicWith(t, "https://music.home.lan", signin.FieldURL),
		"quick connect":           jellyfinBoard(t), "jellyfin password": password,
		"plex code": plexBoard(t), "plex servers": choosing(t, accounts.NewPlex(t), "Den", "Attic"),
		"plex many servers": choosing(t, accounts.NewPlex(t), "1", "2", "3", "4", "5", "6"),
	} {
		designtest.GapsBlank(t, name, shown)
	}
}

// subsonicWith returns the Add Navidrome / Subsonic dialog its board shows, with the address given.
//
// It gets there through the keys and clicks a user would give it:
//   - the server's address and user filled in.
//   - the twelve characters of the password typed.
//   - a test that connected to Navidrome 0.58 with 2,104 albums.
//   - the focus on the control given, by its name.
//
// Parameters:
//   - t: the test.
//   - address: the server's address.
//   - focus: the name of the control in focus.
//
// Returns:
//   - *Dialog: the dialog.
func subsonicWith(t *testing.T, address, focus string) *Dialog {
	t.Helper()

	d := New(Deps{Accounts: accounts.NewAccounts(t), Run: designtest.Run(t)}, named(t, gofiaccounts.KindSubsonic))

	d.Paste(address)
	d.Click(d.control(signin.FieldUser))
	d.Paste("nick")
	d.Click(d.control(signin.FieldPassword))
	d.Paste(designtest.BoardPassword)

	test, _ := d.Click(d.control(testControl))
	require.NotNil(t, test)

	_, _, ok := d.Land(test())
	require.True(t, ok)

	d.Click(d.control(focus))

	return d
}

// jellyfinBoard returns the Add Jellyfin dialog its Quick Connect board shows.
//
// It holds the server's address and the code waiting for approval, with the focus on Use password.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Dialog: the dialog.
func jellyfinBoard(t *testing.T) *Dialog {
	t.Helper()

	accts := accounts.NewAccounts(t)
	accts.Jellyfin.Hold = true

	d := New(Deps{Parent: t.Context(), Accounts: accts, Run: designtest.Run(t)}, named(t, gofiaccounts.KindJellyfin))
	d.Paste(accounts.BoardJellyfinURL)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)
	require.Contains(t, drawn(t, d).Plain(), "4 8 2 1 9 3", "the code shows")

	d.Key(keymap.NextFocus, "")

	t.Cleanup(d.Release)

	return d
}
