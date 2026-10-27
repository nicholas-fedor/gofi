// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestSoundCloudRename covers the Edit dialog of a SoundCloud source: it opens on the name in
// focus, titled Edit and the name, with Cancel and Save, an empty name says so, an unchanged
// name closes the dialog, a new name saves under it, a refused one says why, and the focus keys,
// clicks and esc work as in the other edit dialogs.
func TestSoundCloudRename(t *testing.T) {
	t.Parallel()

	adder := newFake(t)
	src := boardSource()
	d := NewRename(deps(t, adder), src)

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Edit SoundCloud ─")
	assert.Contains(t, plain, "Cancel    Save")
	assert.Equal(t, form.Gaps(renameFields), d.Gaps())

	_, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed, "an unchanged name closes the dialog")

	d.name.Wipe()

	cmd, closed := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}, d.status)

	d.Key("w", "w")
	d.Paste("ork")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	save, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, save)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, d.status)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "a save in flight saves nothing more")

	msg, ok := save().(RenamedMsg)
	require.True(t, ok)
	assert.Equal(t, "work", msg.Account.Name)
	assert.Equal(t, src.Key, msg.Key)

	_, closed, ok = d.Land(msg)
	assert.True(t, ok)
	assert.True(t, closed)

	adder.AddErr = fmt.Errorf("rename: %w", accounts.ErrExists)
	save, _ = d.Key(keymap.Enter, "")
	_, closed, _ = d.Land(save())
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}, d.status)

	for _, step := range []struct {
		key  string
		want int
	}{{key: "tab", want: renameCancelControl}, {key: "tab", want: renameSaveControl}, {key: "up", want: renameCancelControl}} {
		d.Key(step.key, "")
		assert.Equal(t, step.want, d.focus.At, step.key)
	}

	_, closed = d.Click(renameNameControl)
	assert.False(t, closed)
	assert.Equal(t, renameNameControl, d.focus.At)

	_, closed = d.Click(renameControls)
	assert.False(t, closed)

	_, closed = d.Click(renameCancelControl)
	assert.True(t, closed)

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)

	_, _, ok = d.Land(RenamedMsg{Err: nil, Owner: nil, Key: src.Key, Gen: 0})
	assert.False(t, ok, "another dialog's outcome is not the dialog's")
	assert.True(t, strings.HasPrefix(d.title, signindialog.EditTitleCopy))

	d.Release()
}
