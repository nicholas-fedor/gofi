// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestStationDialogAdd covers adding a station: the name, enter, the stream address pasted in,
// the genre and the country, and enter in the last field adding it through the setup with the
// genre and country it gave, which closes the dialog.
func TestStationDialogAdd(t *testing.T) {
	t.Parallel()

	setup := newFakeSetup()
	d := newStationDialog(setup, testRun(t))

	typeKeys(d, "FIP")
	d.key(keymap.Enter, "")
	d.paste("https://icecast.radiofrance.fr/fip-hifi.aac")
	d.key(keymap.NextFocus, "")
	typeKeys(d, "Jazz")
	d.key(keymap.NextFocus, "")
	typeKeys(d, "fr")

	cmd, closed := d.key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, flowStatus{text: addingCopy, tone: toneBusy}, d.status)

	again, _ := d.key(keymap.Enter, "")
	assert.Nil(t, again, "an add in flight is not started twice")

	_, closed, ok := d.land(cmd())
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{"FIP=https://icecast.radiofrance.fr/fip-hifi.aac"}, setup.stations)
	assert.Equal(t, "Jazz", setup.details[0].Genre)
	assert.Equal(t, "fr", setup.details[0].Country)
}

// TestStationDialogURLEnter covers enter in the Stream URL field adding the station, as in the
// first run, with no genre and no country.
func TestStationDialogURLEnter(t *testing.T) {
	t.Parallel()

	setup := newFakeSetup()
	d := newStationDialog(setup, testRun(t))

	typeKeys(d, "FIP")
	d.key(keymap.Enter, "")
	typeKeys(d, "https://fip.example/live")

	cmd, _ := d.key(keymap.Enter, "")
	require.NotNil(t, cmd)

	_, closed, _ := d.land(cmd())
	assert.True(t, closed)
	assert.Equal(t, stations.Details{}, setup.details[0])
}

// TestStationDialogFailures covers a field left empty, a station the setup refuses, which keeps
// the dialog open with the reason, an outcome the dialog no longer waits for, and the keys that
// close it.
func TestStationDialogFailures(t *testing.T) {
	t.Parallel()

	setup := newFakeSetup()
	d := newStationDialog(setup, testRun(t))

	d.focus.at = stationFields + 1
	cmd, _ := d.key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: "Enter the station name", tone: toneFailed}, d.status)

	d.name = newTextField("FIP")
	cmd, _ = d.key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: "Enter the stream URL", tone: toneFailed}, d.status)

	d.url = newTextField("ftp://fip")
	setup.stationErr = stations.ErrBadURL

	cmd, _ = d.key(keymap.Enter, "")
	_, closed, _ := d.land(cmd())
	assert.False(t, closed)
	assert.Equal(t, toneFailed, d.status.tone)

	_, _, ok := d.land(stationAddedMsg{err: nil, owner: d, gen: d.gen - 1})
	assert.True(t, ok)

	_, _, ok = d.land(stateMsg{})
	assert.False(t, ok)

	d.focus.at = stationURLControl
	d.key(backspaceKey, "")
	assert.Equal(t, flowStatus{text: "", tone: toneNone}, d.status)

	d.focus.at = stationFields
	d.paste("x")

	_, closed = d.key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.key(keymap.Esc, "")
	assert.True(t, closed)
	d.release()
}

// TestEditStationDialog covers the Edit station dialog: its fields filled from the station, Save
// changing the station under its old name, a refusal kept in the status line, and Remove asking
// for the remove dialog.
func TestEditStationDialog(t *testing.T) {
	t.Parallel()

	editor := newFakeEditor()
	station := radioBoardStations()[2]
	d := newEditStationDialog(editor, testRun(t), &station)

	assert.Equal(t, "NTS Radio 1", d.name.text())
	assert.Equal(t, "Eclectic", d.genre.text())
	assert.Equal(t, "UK", d.country.text())
	assert.Equal(t, editStationCopy, d.title())

	d.name = newTextField("NTS 1")
	d.focus.at = stationCountryControl
	d.country = newTextField("GB")

	cmd, _ := d.key(keymap.Enter, "")
	assert.Equal(t, flowStatus{text: savingCopy, tone: toneBusy}, d.status)

	editor.updateErr = stations.ErrExists

	_, closed, ok := d.land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, toneFailed, d.status.tone)

	editor.updateErr = nil
	cmd, _ = d.click(stationFields + 2)

	_, closed, _ = d.land(cmd())
	assert.True(t, closed)
	require.Len(t, editor.updates, 2)
	assert.Equal(t, "NTS Radio 1", editor.updates[1].was, "the station is saved under its old name")
	assert.Equal(t, stations.Change{Name: "NTS 1", URL: station.url, Genre: "Eclectic", Country: "GB"},
		editor.updates[1].change)

	cmd, closed = d.click(stationFields)
	assert.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, stationRemoveAskMsg{station: station}, cmd())

	cmd, closed = d.click(stationFields + 1)
	assert.Nil(t, cmd)
	assert.True(t, closed, "Cancel closes the dialog")

	cmd, closed = d.click(stationNameControl)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on a field focuses it")
	assert.Equal(t, stationNameControl, d.focus.at)

	cmd, closed = d.click(stationFields + 3)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click past the controls does nothing")
}

// typeKeys types text into a flow dialog's control in focus, one key press per character.
//
// Parameters:
//   - d: the dialog.
//   - text: the text.
func typeKeys(d flowDialog, text string) {
	for _, char := range text {
		d.key(string(char), string(char))
	}
}
