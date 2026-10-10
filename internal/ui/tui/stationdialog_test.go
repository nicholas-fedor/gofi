// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// TestStationDialogAdd covers adding a station: the name, enter, the stream address pasted in,
// and enter adding it through the setup, which closes the dialog.
func TestStationDialogAdd(t *testing.T) {
	t.Parallel()

	setup := newFakeSetup()
	d := newStationDialog(setup, testRun(t))

	for _, char := range "FIP" {
		d.key(string(char), string(char))
	}

	d.key(enterKey, "")
	d.paste("https://icecast.radiofrance.fr/fip-hifi.aac")

	cmd, closed := d.key(enterKey, "")
	require.False(t, closed)
	assert.Equal(t, flowStatus{text: addingCopy, tone: toneBusy}, d.status)

	again, _ := d.key(enterKey, "")
	assert.Nil(t, again, "an add in flight is not started twice")

	_, closed, ok := d.land(cmd())
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{"FIP=https://icecast.radiofrance.fr/fip-hifi.aac"}, setup.stations)
}

// TestStationDialogFailures covers a field left empty, a station the setup refuses, which keeps
// the dialog open with the reason, an outcome the dialog no longer waits for, and the keys that
// close it.
func TestStationDialogFailures(t *testing.T) {
	t.Parallel()

	setup := newFakeSetup()
	d := newStationDialog(setup, testRun(t))

	d.focus.at = stationAddControl
	cmd, _ := d.key(enterKey, "")
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: "Enter the station name", tone: toneFailed}, d.status)

	d.name = newTextField("FIP")
	d.url = newTextField("ftp://fip")
	setup.stationErr = stations.ErrBadURL

	cmd, _ = d.key(enterKey, "")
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

	d.key(nextPanelKey, "")
	d.key("x", "x")
	d.paste("x")

	_, closed = d.key(enterKey, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.key(escKey, "")
	assert.True(t, closed)
	d.release()
}

// TestStationDialogDraw covers the dialog's two fields and its buttons, drawn as the Add
// Navidrome / Subsonic dialog is.
func TestStationDialogDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(80, 19, pal.base)
	area := rect{col: 0, row: 0, width: 80, height: 19}

	newStationDialog(newFakeSetup(), testRun(t)).draw(cv, &area, pal)

	text := cv.Plain()
	for _, want := range []string{"╭─ Add station ─", "Name", "Stream URL", "Cancel    Add station"} {
		assert.Contains(t, text, want)
	}

	assert.Len(t, strings.Split(strings.TrimSpace(text), "\n"), formHeight(stationFields))
}
