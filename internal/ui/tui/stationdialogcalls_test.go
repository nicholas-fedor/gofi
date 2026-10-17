// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestStationDialogSubmit covers the calls the dialogs start: an add with the genre and country
// trimmed, a save under the station's old name, and a call in flight not started twice.
func TestStationDialogSubmit(t *testing.T) {
	t.Parallel()

	editor := newFakeEditor()
	add := newStationDialog(editor, testRun(t))
	add.name, add.url = form.NewInput(" FIP "), form.NewInput("https://fip.example/live")
	add.genre, add.country = form.NewInput(" Jazz "), form.NewInput(" fr ")

	cmd := add.submit()
	require.NotNil(t, cmd)
	assert.Nil(t, add.submit(), "an add in flight is not started twice")
	assert.Equal(t, stationAddedMsg{err: nil, owner: add, gen: 1}, cmd())
	assert.Equal(t, []string{"FIP=https://fip.example/live"}, editor.added)
	assert.Equal(t, stations.Details{Genre: "Jazz", Country: "fr"}, editor.details[0])

	station := radioBoardStations()[radioBoardCursor]
	edit := newEditStationDialog(editor, testRun(t), &station)

	cmd = edit.submit()
	require.NotNil(t, cmd)
	assert.Equal(t, stationSavedMsg{err: nil, owner: edit, gen: 1}, cmd())
	assert.Equal(t, editorUpdate{was: "NTS Radio 1", change: stations.Change{
		Name: "NTS Radio 1", URL: station.url, Genre: "Eclectic", Country: "UK",
	}}, editor.updates[0])
	assert.Equal(t, editStationCopy, edit.title())
	assert.Equal(t, addStationCopy, add.title())
}
