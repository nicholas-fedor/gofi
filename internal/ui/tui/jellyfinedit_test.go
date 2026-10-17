// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// jellyfinEdit returns the Edit dialog of the board's Jellyfin server with editor.
//
// Parameters:
//   - t: the test.
//   - editor: saves the edit.
//
// Returns:
//   - *jellyfinDialog: the dialog.
func jellyfinEdit(t *testing.T, editor SourceEditor) *jellyfinDialog {
	t.Helper()

	src := Source{Key: boardJellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin}

	return newJellyfinEdit(&jellyfinEditDeps{
		parent: t.Context(), editor: editor, run: testRun(t), src: &src,
		details: serverDetails{url: boardJellyfinURL, user: "nick"},
	})
}

// TestNewJellyfinEdit covers the dialog as it opens: titled Edit and the server's name, Save in
// place of Add source, its name, address and user filled in, the focus on the name, with Save
// after Cancel in the Quick Connect mode, and its controls counted after the name.
func TestNewJellyfinEdit(t *testing.T) {
	t.Parallel()

	d := jellyfinEdit(t, nil)

	assert.Equal(t, "Edit Jellyfin", d.title)
	assert.Equal(t, saveCopy, d.action)
	assert.Equal(t, "Jellyfin", d.name.Text())
	assert.Equal(t, boardJellyfinURL, d.url.Text())
	assert.Equal(t, jellyfinNameControl, d.at())
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, form.Focus{At: 0, Count: jellyfinQuickControls + 2}, d.focus)
	assert.Equal(t, formZone{index: jellyfinURLControl + 1}, d.zone(jellyfinURLControl))
	assert.Equal(t, form.Gaps(jellyfinFields+1), d.Gaps())

	editKeys(t, d, keymap.Enter)
	assert.Same(t, &d.url, d.field(), "enter moves on from the name")

	d.focus.At = jellyfinUsePasswordControl + 1
	editKeys(t, d, keymap.Enter)
	assert.True(t, d.withPassword)
	assert.Equal(t, form.Focus{At: jellyfinUserControl + 1, Count: jellyfinPasswordControls + 1}, d.focus)
}

// TestJellyfinEditSave covers Save in the Quick Connect mode, which keeps the token: an empty
// name is refused without a call, a refused name says why, a save that works closes the
// dialog, and a new user without a new sign-in is refused, since the token belongs to the old one.
func TestJellyfinEditSave(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockSourceEditor(t)
	d := jellyfinEdit(t, editor)

	d.name = form.NewInput("")
	d.focus.At = jellyfinQuickSaveControl + 1
	cmd, closed := d.press()
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name = form.NewInput("Den")

	editor.EXPECT().EditJellyfin(mock.Anything, boardJellyfinKey, "Den", boardJellyfinURL).
		Return(accounts.Connection{}, accounts.ErrReservedName).Once()

	assert.False(t, dialogLanded(t, d, d.save()))
	assert.Equal(t, form.Status{Text: reservedNameCopy, Tone: form.ToneFailed}, d.status)

	editor.EXPECT().EditJellyfin(mock.Anything, boardJellyfinKey, "Den", boardJellyfinURL).
		Return(jellyfinConn(), nil).Once()

	assert.True(t, dialogLanded(t, d, d.save()))

	d.url = form.NewInput("")
	assert.Nil(t, d.save())
	assert.Equal(t, form.Status{Text: "Enter the server URL", Tone: form.ToneFailed}, d.status)

	d.url = form.NewInput(boardJellyfinURL)
	d.user = form.NewInput("someone-else")
	assert.Nil(t, d.save(), "a new user without a sign-in calls nothing")
	assert.Equal(t, form.Status{Text: newUserSignsInCopy, Tone: form.ToneFailed}, d.status)
}

// TestJellyfinEditPassword covers the password mode: Save with no password keeps the token, and
// with a password signs in again as the server's device, and the password leaves its field.
func TestJellyfinEditPassword(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockSourceEditor(t)
	d := jellyfinEdit(t, editor)
	d.switchMode()

	editor.EXPECT().EditJellyfin(mock.Anything, boardJellyfinKey, "Jellyfin", boardJellyfinURL).
		Return(jellyfinConn(), nil).Once()

	d.focus.At = jellyfinAddControl + 1
	cmd, _ := d.press()
	assert.True(t, dialogLanded(t, d, cmd), "no password keeps the token")

	d.password.Insert(boardPassword)

	editor.EXPECT().EditJellyfinPassword(mock.Anything, boardJellyfinKey, "Jellyfin", boardJellyfinURL, "nick",
		mock.Anything).Return(jellyfinConn(), nil).Once()

	cmd = d.login()
	assert.True(t, d.password.Empty())
	assert.True(t, dialogLanded(t, d, cmd))
}

// TestJellyfinEditQuickConnect covers Quick Connect in an edit: enter in the address starts it as
// the server's device, and the approval saves the edit with the name.
func TestJellyfinEditQuickConnect(t *testing.T) {
	t.Parallel()

	server := quickConnectServer(t)
	qc, err := jellyfin.StartQuickConnect(t.Context(), server.URL, "dev-1", httpx.NewClient())
	require.NoError(t, err)

	editor := mocks.NewMockSourceEditor(t)
	d := jellyfinEdit(t, editor)
	d.name = form.NewInput(" Den ")

	editor.EXPECT().StartJellyfinEdit(mock.Anything, boardJellyfinKey, boardJellyfinURL).Return(qc, nil).Once()
	editor.EXPECT().EditJellyfinQuick(mock.Anything, boardJellyfinKey, "Den", qc).Return(jellyfinConn(), nil).Once()

	d.focus.At = jellyfinURLControl + 1
	start, _ := d.press()
	require.NotNil(t, start)

	wait, closed, ok := d.Land(start())
	require.True(t, ok)
	assert.False(t, closed)
	assert.NotNil(t, d.qc)
	assert.True(t, dialogLanded(t, d, wait), "the approval saves the edit")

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
	assert.Contains(t, quick, stationNameCopy)
	assert.Contains(t, quick, usePasswordCopy)
	assert.Contains(t, quick, saveCopy)

	d.switchMode()

	cv = canvas.New(80, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 30}, pal)

	password := cv.Plain()
	assert.Contains(t, password, quickConnectCopy)
	assert.Contains(t, password, form.UnchangedCopy)
}
