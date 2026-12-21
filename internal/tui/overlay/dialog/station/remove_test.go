// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestRemoveKey covers the remove dialog's keys:
//   - y and enter remove the station and close the dialog.
//   - n and esc close it.
//   - every other key waits.
func TestRemoveKey(t *testing.T) {
	t.Parallel()

	station := ntsRadio()

	for _, key := range []string{keymap.Confirm, keymap.Enter} {
		editor := radio.NewStations()
		d := newRemove(deps(t, editor), &station)

		cmd, closed := d.Key(key, "")
		require.True(t, closed, key)
		assert.Equal(t, removedMsg{Err: nil, Name: "NTS Radio 1"}, cmd(), key)
		assert.Equal(t, []string{"NTS Radio 1"}, editor.Removed, key)
	}

	editor := radio.NewStations()
	d := newRemove(deps(t, editor), &station)

	for _, key := range []string{keymap.Cancel, keymap.Esc} {
		cmd, closed := d.Key(key, "")
		assert.True(t, closed, key)
		assert.Nil(t, cmd, key)
	}

	cmd, closed := d.Key("x", "x")
	assert.False(t, closed)
	assert.Nil(t, cmd)
	assert.Empty(t, editor.Removed)

	_, _, ok := d.Land(removedMsg{Err: nil, Name: "NTS Radio 1"})
	assert.False(t, ok, "the dialog waits for no outcome")
	assert.Nil(t, d.Paste("x"))
	d.Release()
}

// TestRemoveDraw covers the dialog drawn as the Sources view's remove dialog is, with the station's
// name in its title, its stream URL, and Cancel beside Remove. Clicks on the buttons go to the
// dialog as clicks on a flow dialog's controls do.
func TestRemoveDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	station := ntsRadio()
	d := newRemove(deps(t, radio.NewStations()), &station)

	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	text := cv.Plain()
	assert.Contains(t, text, "╭─ Remove NTS Radio 1 ─")
	assert.Contains(t, text, station.URL)
	assert.Contains(t, text, " Cancel    Remove ")

	tags := zoneTags(cv)
	assert.Contains(t, tags, dialog.ControlZone{Index: removeCancelControl})
	assert.Contains(t, tags, dialog.ControlZone{Index: removeConfirmControl})
	assert.Contains(t, tags, box.Zone{})
	assert.Equal(t, 1, strings.Count(text, "Remove NTS Radio 1"))
}
