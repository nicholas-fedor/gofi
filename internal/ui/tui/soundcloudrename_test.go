// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// TestSoundCloudRename covers the Edit dialog of a SoundCloud source: it opens on the name in
// focus, titled Edit and the name, with Cancel and Save, an empty name says so, an unchanged
// name closes the dialog, a new name saves under it, a refused one says why, and the focus keys,
// clicks and esc work as in the other edit dialogs.
func TestSoundCloudRename(t *testing.T) {
	t.Parallel()

	adder := newFakeSoundCloud(t)
	src := boardSoundCloudSource()
	d := newSoundCloudRename(adder, testRun(t), &src)

	pal := gofiPalette(t)
	cv := canvas.New(120, 30, pal.Base)
	d.draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Edit SoundCloud ─")
	assert.Contains(t, plain, "Cancel    Save")
	assert.Equal(t, formGaps(renameFields), d.gaps())

	_, closed := d.key(keymap.Enter, "")
	assert.True(t, closed, "an unchanged name closes the dialog")

	d.name.wipe()

	cmd, closed := d.key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, flowStatus{text: missingCopy + nameWhatCopy, tone: toneFailed}, d.status)

	d.key("w", "w")
	d.paste("ork")
	assert.Equal(t, flowStatus{text: "", tone: toneNone}, d.status)

	save, closed := d.key(keymap.Enter, "")
	require.NotNil(t, save)
	assert.False(t, closed)
	assert.Equal(t, flowStatus{text: savingCopy, tone: toneBusy}, d.status)

	again, _ := d.key(keymap.Enter, "")
	assert.Nil(t, again, "a save in flight saves nothing more")

	msg, ok := save().(soundcloudRenamedMsg)
	require.True(t, ok)
	assert.Equal(t, "work", msg.src.Name)
	assert.Equal(t, src.Key, msg.src.Key)

	_, closed, ok = d.land(msg)
	assert.True(t, ok)
	assert.True(t, closed)

	adder.addErr = fmt.Errorf("rename: %w", accounts.ErrExists)
	save, _ = d.key(keymap.Enter, "")
	_, closed, _ = d.land(save())
	assert.False(t, closed)
	assert.Equal(t, flowStatus{text: nameTakenCopy, tone: toneFailed}, d.status)

	for _, step := range []struct {
		key  string
		want int
	}{{key: "tab", want: renameCancelControl}, {key: "tab", want: renameSaveControl}, {key: "up", want: renameCancelControl}} {
		d.key(step.key, "")
		assert.Equal(t, step.want, d.focus.at, step.key)
	}

	_, closed = d.click(renameNameControl)
	assert.False(t, closed)
	assert.Equal(t, renameNameControl, d.focus.at)

	_, closed = d.click(renameControls)
	assert.False(t, closed)

	_, closed = d.click(renameCancelControl)
	assert.True(t, closed)

	_, closed = d.key(keymap.Esc, "")
	assert.True(t, closed)

	_, _, ok = d.land(soundcloudRenamedMsg{err: nil, owner: nil, src: src, gen: 0})
	assert.False(t, ok, "another dialog's outcome is not the dialog's")
	assert.True(t, strings.HasPrefix(d.title, editTitleCopy))

	d.release()
}
