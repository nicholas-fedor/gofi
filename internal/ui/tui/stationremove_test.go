// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestStationRemoveKeys covers the remove dialog's keys: y and enter remove the station and close
// the dialog, n and esc close it, and every other key waits.
func TestStationRemoveKeys(t *testing.T) {
	t.Parallel()

	station := radioBoardStations()[radioBoardCursor]

	for _, key := range []string{keymap.Confirm, keymap.Enter} {
		editor := newFakeEditor()
		d := newStationRemoveDialog(editor, testRun(t), &station)

		cmd, closed := d.Key(key, "")
		require.True(t, closed, key)
		assert.Equal(t, stationRemovedMsg{err: nil, name: "NTS Radio 1"}, cmd(), key)
		assert.Equal(t, []string{"NTS Radio 1"}, editor.removed, key)
	}

	editor := newFakeEditor()
	d := newStationRemoveDialog(editor, testRun(t), &station)

	for _, key := range []string{keymap.Cancel, keymap.Esc} {
		cmd, closed := d.Key(key, "")
		assert.True(t, closed, key)
		assert.Nil(t, cmd, key)
	}

	cmd, closed := d.Key("x", "x")
	assert.False(t, closed)
	assert.Nil(t, cmd)
	assert.Empty(t, editor.removed)

	_, _, ok := d.Land(stationRemovedMsg{err: nil, name: "NTS Radio 1"})
	assert.False(t, ok, "the dialog waits for no outcome")
	assert.Nil(t, d.Paste("x"))
	d.Release()
}

// TestStationRemoveClicks covers a click on Remove removing the station and one on Cancel closing
// the dialog, both closing it, and a place past the buttons doing nothing.
func TestStationRemoveClicks(t *testing.T) {
	t.Parallel()

	station := radioBoardStations()[radioBoardCursor]
	editor := newFakeEditor()
	d := newStationRemoveDialog(editor, testRun(t), &station)

	cmd, closed := d.Click(removeCancelControl)
	assert.True(t, closed)
	assert.Nil(t, cmd)

	cmd, closed = d.Click(removeConfirmControl)
	assert.True(t, closed)
	require.NotNil(t, cmd)
	cmd()
	assert.Equal(t, []string{"NTS Radio 1"}, editor.removed)

	cmd, closed = d.Click(2)
	assert.False(t, closed)
	assert.Nil(t, cmd)
}

// TestStationRemoveDraw covers the dialog drawn as the Sources view's remove dialog is: the
// station's name in its title, its stream URL, and Cancel beside Remove, whose clicks reach the
// dialog as a flow dialog's controls do.
func TestStationRemoveDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	station := radioBoardStations()[radioBoardCursor]
	d := newStationRemoveDialog(newFakeEditor(), testRun(t), &station)

	cv := canvas.New(120, 30, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	text := cv.Plain()
	assert.Contains(t, text, "╭─ Remove NTS Radio 1 ─")
	assert.Contains(t, text, station.url)
	assert.Contains(t, text, " Cancel    Remove ")

	tags := zoneTags(cv)
	assert.Contains(t, tags, dialog.ControlZone{Index: removeCancelControl})
	assert.Contains(t, tags, dialog.ControlZone{Index: removeConfirmControl})
	assert.Contains(t, tags, dialog.BoxZone{})
	assert.Equal(t, 1, strings.Count(text, "Remove NTS Radio 1"))
}
