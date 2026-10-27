// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin/mocks"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// jellyfinEdit returns the Edit dialog of the board's Jellyfin server with editor.
//
// Parameters:
//   - t: the test.
//   - editor: saves the edit.
//
// Returns:
//   - *Dialog: the dialog.
func jellyfinEdit(t *testing.T, editor Accounts) *Dialog {
	t.Helper()

	return NewEdit(deps(t, editor), &signindialog.Source{
		Key: boardJellyfinKey, Name: "Jellyfin", URL: designtest.BoardJellyfinURL, User: "nick",
	})
}

// atURL matches the inputs that give the address rawURL.
//
// Parameters:
//   - rawURL: the address.
//
// Returns:
//   - any: the matcher.
func atURL(rawURL string) any {
	return mock.MatchedBy(func(in *signin.Inputs) bool { return in.Text[signin.FieldURL] == rawURL })
}

// TestNewJellyfinEdit covers the dialog as it opens: titled Edit and the server's name, Save in
// place of Add source, its name, address and user filled in, the focus on the name, with Save
// after Cancel in the Quick Connect mode, and its controls counted after the name.
func TestNewJellyfinEdit(t *testing.T) {
	t.Parallel()

	d := jellyfinEdit(t, nil)

	assert.Equal(t, "Edit Jellyfin", d.title)
	assert.Equal(t, dialog.SaveCopy, d.action)
	assert.Equal(t, "Jellyfin", d.name.Text())
	assert.Equal(t, designtest.BoardJellyfinURL, d.url.Text())
	assert.Equal(t, nameControl, d.at())
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, form.Focus{At: 0, Count: quickControls + 2}, d.focus)
	assert.Equal(t, dialog.ControlZone{Index: urlControl + 1}, d.zone(urlControl))
	assert.Equal(t, form.Gaps(formFields+1), d.Gaps())

	designtest.Keys(t, d, keymap.Enter)
	assert.Same(t, &d.url, d.field(), "enter moves on from the name")

	d.focus.At = usePasswordControl + 1
	designtest.Keys(t, d, keymap.Enter)
	assert.True(t, d.withPassword)
	assert.Equal(t, form.Focus{At: userControl + 1, Count: passwordControls + 1}, d.focus)
}

// TestJellyfinEditSave covers Save in the Quick Connect mode, which keeps the token: an empty
// name is refused without a call, a refused name says why, a save that works closes the
// dialog, and a new user without a new sign-in is refused, since the token belongs to the old one.
func TestJellyfinEditSave(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := jellyfinEdit(t, editor)

	d.name = form.NewInput("")
	d.focus.At = quickSaveControl + 1
	cmd, closed := d.press()
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name = form.NewInput("Den")

	editor.EXPECT().Edit(mock.Anything, boardJellyfinKey, "Den", jellyfin.MethodPassword, atURL(designtest.BoardJellyfinURL)).
		Return(source.Connection{}, accounts.ErrReservedName).Once()

	assert.False(t, designtest.Landed(t, d, d.save()))
	assert.Equal(t, form.Status{Text: "The names local and gofi are taken", Tone: form.ToneFailed}, d.status)

	editor.EXPECT().Edit(mock.Anything, boardJellyfinKey, "Den", jellyfin.MethodPassword, atURL(designtest.BoardJellyfinURL)).
		Return(designtest.JellyfinConn(), nil).Once()

	assert.True(t, designtest.Landed(t, d, d.save()))

	d.url = form.NewInput("")
	assert.Nil(t, d.save())
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	d.url = form.NewInput(designtest.BoardJellyfinURL)
	d.user = form.NewInput("someone-else")
	assert.Nil(t, d.save(), "a new user without a sign-in calls nothing")
	assert.Equal(t, form.Status{Text: status.NewUserSignsInCopy, Tone: form.ToneFailed}, d.status)
}

// TestJellyfinEditPassword covers the password mode: Save with no password keeps the token, and
// with a password signs in again as the server's device, and the password leaves its field.
func TestJellyfinEditPassword(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := jellyfinEdit(t, editor)
	d.switchMode()

	editor.EXPECT().Edit(mock.Anything, boardJellyfinKey, "Jellyfin", jellyfin.MethodPassword,
		atURL(designtest.BoardJellyfinURL)).
		Return(designtest.JellyfinConn(), nil).Once()

	d.focus.At = addControl + 1
	cmd, _ := d.press()
	assert.True(t, designtest.Landed(t, d, cmd), "no password keeps the token")

	d.password.Insert(designtest.BoardPassword)

	editor.EXPECT().Edit(mock.Anything, boardJellyfinKey, "Jellyfin", jellyfin.MethodPassword,
		mock.MatchedBy(func(in *signin.Inputs) bool {
			return in.Text[signin.FieldUser] == "nick" && in.Secrets[signin.FieldPassword].Reveal() == designtest.BoardPassword
		})).Return(designtest.JellyfinConn(), nil).Once()

	cmd = d.login()
	assert.True(t, d.password.Empty())
	assert.True(t, designtest.Landed(t, d, cmd))
}

// TestJellyfinEditQuickConnect covers Quick Connect in an edit: enter in the address starts it as
// the server's device, and the approval saves the edit with the name.
func TestJellyfinEditQuickConnect(t *testing.T) {
	t.Parallel()

	flow, err := designtest.NewJellyfin(t).Begin(t.Context(), accounts.KindJellyfin, jellyfin.MethodQuickConnect, nil)
	require.NoError(t, err)

	editor := mocks.NewMockAccounts(t)
	d := jellyfinEdit(t, editor)
	d.name = form.NewInput(" Den ")

	editor.EXPECT().BeginAgain(mock.Anything, boardJellyfinKey, jellyfin.MethodQuickConnect,
		atURL(designtest.BoardJellyfinURL)).Return(flow, nil).Once()
	editor.EXPECT().EditSignIn(mock.Anything, boardJellyfinKey, "Den", flow).Return(designtest.JellyfinConn(), nil).Once()

	d.focus.At = urlControl + 1
	start, _ := d.press()
	require.NotNil(t, start)

	wait, closed, ok := d.Land(start())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, designtest.BoardQuickCode, d.code)
	assert.True(t, designtest.Landed(t, d, wait), "the approval saves the edit")

	t.Cleanup(d.Release)
}

// TestJellyfinEditDraw covers both modes as they draw: the Name first, Save after Cancel, and in
// the password mode an empty password reading unchanged.
func TestJellyfinEditDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := jellyfinEdit(t, nil)

	cv := canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)

	quick := cv.Plain()
	assert.Contains(t, quick, "Edit Jellyfin")
	assert.Contains(t, quick, form.NameCopy)
	assert.Contains(t, quick, usePasswordCopy)
	assert.Contains(t, quick, dialog.SaveCopy)

	d.switchMode()

	cv = canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)

	password := cv.Plain()
	assert.Contains(t, password, quickConnectCopy)
	assert.Contains(t, password, form.UnchangedCopy)
}
