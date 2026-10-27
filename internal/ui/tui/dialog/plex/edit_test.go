// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex/mocks"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// plexEdit returns the Edit dialog of the board's Plex server with editor.
//
// Parameters:
//   - t: the test.
//   - editor: saves the new name.
//
// Returns:
//   - *EditDialog: the dialog.
func plexEdit(t *testing.T, editor Accounts) *EditDialog {
	t.Helper()

	return NewEdit(deps(t, editor, designtest.Now), &signindialog.Source{Key: boardPlexKey, Name: "Plex", URL: "", User: ""})
}

// TestPlexEditSave covers Save: an unchanged name closes the dialog at once, an empty one is
// refused, a name another source has says so, and a new name saved closes the dialog.
func TestPlexEditSave(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := plexEdit(t, editor)

	cmd, closed := d.Click(editSaveControl)
	assert.Nil(t, cmd)
	assert.True(t, closed, "an unchanged name closes the dialog")

	d.name = form.NewInput(" ")
	_, closed = d.save()
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name = form.NewInput("Den")

	editor.EXPECT().RenameSource(mock.Anything, boardPlexKey, "Den").Return(source.Connection{}, accounts.ErrExists).Once()

	cmd, _ = d.save()
	_, again := d.save()
	assert.False(t, again, "one save at a time")
	assert.False(t, designtest.Landed(t, d, cmd))
	assert.Equal(t, form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}, d.status)

	editor.EXPECT().RenameSource(mock.Anything, boardPlexKey, "Den").Return(designtest.PlexConn(), nil).Once()

	d.focus.At = editNameControl
	cmd, _ = d.press()
	assert.True(t, designtest.Landed(t, d, cmd))

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok, "not the dialog's outcome")
}

// TestPlexEditLinkAgain covers Link again, which closes the dialog and asks for the Link Plex
// dialog of the server, Cancel, which closes it, and a click outside the controls.
func TestPlexEditLinkAgain(t *testing.T) {
	t.Parallel()

	d := plexEdit(t, nil)

	cmd, closed := d.Click(editLinkControl)
	assert.True(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, signindialog.AgainMsg{Key: boardPlexKey}, cmd())

	_, closed = d.Click(editCancelControl)
	assert.True(t, closed)

	cmd, closed = d.Click(editControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(editNameControl)
	assert.False(t, closed)

	pal := designtest.Palette(t)
	cv := canvas.New(80, 20, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 20}, pal)
	assert.Contains(t, cv.Plain(), linkAgainCopy)
	assert.Contains(t, cv.Plain(), "Edit Plex")
}
