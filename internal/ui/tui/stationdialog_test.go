// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestStationDialogAdd covers adding a station: the name, enter, the stream address pasted in,
// the genre and the country, and enter in the last field adding it through the setup with the
// genre and country it gave, which closes the dialog.
func TestStationDialogAdd(t *testing.T) {
	t.Parallel()

	setup := newFakeSetup()
	d := newStationDialog(setup, testRun(t))

	typeKeys(d, "FIP")
	d.Key(keymap.Enter, "")
	d.Paste("https://icecast.radiofrance.fr/fip-hifi.aac")
	d.Key(keymap.NextFocus, "")
	typeKeys(d, "Jazz")
	d.Key(keymap.NextFocus, "")
	typeKeys(d, "fr")

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "an add in flight is not started twice")

	_, closed, ok := d.Land(cmd())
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
	d.Key(keymap.Enter, "")
	typeKeys(d, "https://fip.example/live")

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	_, closed, _ := d.Land(cmd())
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

	d.focus.At = stationFields + 1
	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the station name", Tone: form.ToneFailed}, d.status)

	d.name = form.NewInput("FIP")
	cmd, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the stream URL", Tone: form.ToneFailed}, d.status)

	d.url = form.NewInput("ftp://fip")
	setup.stationErr = stations.ErrBadURL

	cmd, _ = d.Key(keymap.Enter, "")
	_, closed, _ := d.Land(cmd())
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, d.status.Tone)

	_, _, ok := d.Land(stationAddedMsg{err: nil, owner: d, gen: d.gen - 1})
	assert.True(t, ok)

	_, _, ok = d.Land(stateMsg{})
	assert.False(t, ok)

	d.focus.At = stationURLControl
	d.Key(keymap.Backspace, "")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	d.focus.At = stationFields
	d.Paste("x")

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)
	d.Release()
}

// TestEditStationDialog covers the Edit station dialog: its fields filled from the station, Save
// changing the station under its old name, a refusal kept in the status line, and Remove asking
// for the remove dialog.
func TestEditStationDialog(t *testing.T) {
	t.Parallel()

	editor := newFakeEditor()
	station := radioBoardStations()[2]
	d := newEditStationDialog(editor, testRun(t), &station)

	assert.Equal(t, "NTS Radio 1", d.name.Text())
	assert.Equal(t, "Eclectic", d.genre.Text())
	assert.Equal(t, "UK", d.country.Text())
	assert.Equal(t, editStationCopy, d.title())

	d.name = form.NewInput("NTS 1")
	d.focus.At = stationCountryControl
	d.country = form.NewInput("GB")

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, d.status)

	editor.updateErr = stations.ErrExists

	_, closed, ok := d.Land(cmd())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, d.status.Tone)

	editor.updateErr = nil
	cmd, _ = d.Click(stationFields + 2)

	_, closed, _ = d.Land(cmd())
	assert.True(t, closed)
	require.Len(t, editor.updates, 2)
	assert.Equal(t, "NTS Radio 1", editor.updates[1].was, "the station is saved under its old name")
	assert.Equal(t, stations.Change{Name: "NTS 1", URL: station.url, Genre: "Eclectic", Country: "GB"},
		editor.updates[1].change)

	cmd, closed = d.Click(stationFields)
	assert.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, stationRemoveAskMsg{station: station}, cmd())

	cmd, closed = d.Click(stationFields + 1)
	assert.Nil(t, cmd)
	assert.True(t, closed, "Cancel closes the dialog")

	cmd, closed = d.Click(stationNameControl)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click on a field focuses it")
	assert.Equal(t, stationNameControl, d.focus.At)

	cmd, closed = d.Click(stationFields + 3)
	assert.Nil(t, cmd)
	assert.False(t, closed, "a click past the controls does nothing")
}

// typeKeys types text into a flow dialog's control in focus, one key press per character.
//
// Parameters:
//   - d: the dialog.
//   - text: the text.
func typeKeys(d dialog.Dialog, text string) {
	for _, char := range text {
		d.Key(string(char), string(char))
	}
}

// TestStationAddedCall covers the add of a station naming the dialog that asked and the call's
// number, so the dialog takes in its current add alone.
func TestStationAddedCall(t *testing.T) {
	t.Parallel()

	d := &stationDialog{gen: 2}

	current, mine := dialog.Claim(d, 2, stationAddedMsg{owner: d, gen: 2})
	assert.True(t, current)
	assert.True(t, mine)
}
