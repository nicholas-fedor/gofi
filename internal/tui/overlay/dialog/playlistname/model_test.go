// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestNew covers the name dialogs as they open, both with the focus on the field:
//   - New playlist, with its field empty and Create its button.
//   - Rename playlist, with the playlist's name in its field and Save its button.
func TestNew(t *testing.T) {
	t.Parallel()

	created := NewCreate(Deps{Save: nil, Done: nil, Run: nil})
	assert.Equal(t, NewTitle, created.Title())
	assert.Equal(t, createCopy, created.action)
	assert.Empty(t, created.Name())
	assert.Equal(t, FieldControl, created.Focus())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, created.Status())

	renamed := NewRename(Deps{Save: nil, Done: nil, Run: nil}, "Late Night")
	assert.Equal(t, RenameTitle, renamed.Title())
	assert.Equal(t, box.SaveCopy, renamed.action)
	assert.Equal(t, status.SavingCopy, renamed.busy)
	assert.Equal(t, "Late Night", renamed.Name())

	renamed.Release()
	renamed.OverPanel()
}

// TestDialogLand covers a name the playlists refuse. The status line names it, and the dialog
// stays open. It also covers the outcome of a save the dialog no longer waits for or of another
// dialog, which the dialog drops.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	d, _ := testDialog(t, playlists.ErrExists)
	d.Paste("Late Night")

	cmd, _ := d.press()
	msg := cmd()

	_, closed, ok := d.Land(msg)
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, status.NameTakenCopy, d.Status().Text)

	_, _, ok = d.Land(msg)
	assert.True(t, ok, "an old save is still the dialog's")

	other, _ := testDialog(t, nil)
	_, _, ok = other.Land(msg)
	assert.False(t, ok, "another dialog's save is not this one's")

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}
