// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// plexEdit returns the Edit dialog of the board's Plex server with editor.
//
// Parameters:
//   - t: the test.
//   - editor: saves the new name.
//
// Returns:
//   - *plexEditDialog: the dialog.
func plexEdit(t *testing.T, editor SourceEditor) *plexEditDialog {
	t.Helper()

	src := Source{Key: boardPlexKey, Name: "Plex", Kind: accounts.KindPlex}

	return newPlexEdit(editor, testRun(t), &src)
}

// TestPlexEditKeys covers the dialog as it opens, titled Edit and the server's name with the
// name in focus, the keys that edit the name and clear the status line, a paste into it, and
// esc, which closes the dialog.
func TestPlexEditKeys(t *testing.T) {
	t.Parallel()

	d := plexEdit(t, nil)
	assert.Equal(t, "Edit Plex", d.title)
	assert.Equal(t, plexEditNameControl, d.focus.At)
	assert.Equal(t, form.Gaps(plexEditFields), d.Gaps())

	d.status = form.Status{Text: missingCopy + nameWhatCopy, Tone: form.ToneFailed}
	editKeys(t, d, "-", "2")
	assert.Equal(t, "Plex-2", d.name.Text())
	assert.Equal(t, form.ToneNone, d.status.Tone)

	d.Paste("x")
	assert.Equal(t, "Plex-2x", d.name.Text())

	editKeys(t, d, keymap.NextFocus, "y")
	assert.Equal(t, "Plex-2x", d.name.Text(), "a button takes no text")
	d.Paste("z")
	assert.Equal(t, "Plex-2x", d.name.Text())

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Release()
}

// TestPlexEditSave covers Save: an unchanged name closes the dialog at once, an empty one is
// refused, a name another source has says so, and a new name saved closes the dialog.
func TestPlexEditSave(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockSourceEditor(t)
	d := plexEdit(t, editor)

	cmd, closed := d.Click(plexEditSaveControl)
	assert.Nil(t, cmd)
	assert.True(t, closed, "an unchanged name closes the dialog")

	d.name = form.NewInput(" ")
	_, closed = d.save()
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name = form.NewInput("Den")

	editor.EXPECT().RenameSource(mock.Anything, boardPlexKey, "Den").Return(accounts.Connection{}, accounts.ErrExists).Once()

	cmd, _ = d.save()
	_, again := d.save()
	assert.False(t, again, "one save at a time")
	assert.False(t, dialogLanded(t, d, cmd))
	assert.Equal(t, form.Status{Text: nameTakenCopy, Tone: form.ToneFailed}, d.status)

	editor.EXPECT().RenameSource(mock.Anything, boardPlexKey, "Den").Return(plexConn(), nil).Once()

	d.focus.At = plexEditNameControl
	cmd, _ = d.press()
	assert.True(t, dialogLanded(t, d, cmd))

	_, _, ok := d.Land(sourceTestedMsg{err: nil, key: boardPlexKey})
	assert.False(t, ok, "not the dialog's outcome")
}

// TestPlexEditLinkAgain covers Link again, which closes the dialog and asks for the Link Plex
// dialog of the server, Cancel, which closes it, and a click outside the controls.
func TestPlexEditLinkAgain(t *testing.T) {
	t.Parallel()

	d := plexEdit(t, nil)

	cmd, closed := d.Click(plexEditLinkControl)
	assert.True(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, signInMsg{key: boardPlexKey}, cmd())

	_, closed = d.Click(plexEditCancelControl)
	assert.True(t, closed)

	cmd, closed = d.Click(plexEditControls)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(plexEditNameControl)
	assert.False(t, closed)

	pal := designtest.Palette(t)
	cv := canvas.New(80, 20, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 80, Height: 20}, pal)
	assert.Contains(t, cv.Plain(), linkAgainCopy)
	assert.Contains(t, cv.Plain(), "Edit Plex")
}
