// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestSubmit covers the calls the dialogs start:
//   - an add with the genre and country trimmed.
//   - a save under the station's old name.
//   - a call in flight, which is not started twice.
func TestSubmit(t *testing.T) {
	t.Parallel()

	editor := designtest.NewStations()
	add := New(deps(t, editor))
	add.name, add.url = form.NewInput(" FIP "), form.NewInput("https://fip.example/live")
	add.genre, add.country = form.NewInput(" Jazz "), form.NewInput(" fr ")

	cmd := add.submit()
	require.NotNil(t, cmd)
	assert.Nil(t, add.submit(), "an add in flight is not started twice")
	assert.Equal(t, AddedMsg{Err: nil, Owner: add, Gen: 1}, cmd())
	assert.Equal(t, []string{"FIP=https://fip.example/live"}, editor.Added)
	assert.Equal(t, stations.Details{Genre: "Jazz", Country: "fr", Codec: "", Homepage: "", UUID: "", Kbps: 0, Variable: false}, editor.Details[0])

	station := ntsRadio()
	edit := NewEdit(deps(t, editor), &station)

	cmd = edit.submit()
	require.NotNil(t, cmd)
	assert.Equal(t, SavedMsg{Err: nil, Owner: edit, Gen: 1}, cmd())
	assert.Equal(t, designtest.StationUpdate{Was: "NTS Radio 1", Change: stations.Change{
		Name: "NTS Radio 1", URL: station.URL, Genre: "Eclectic", Country: "UK",
	}}, editor.Updates[0])
	assert.Equal(t, editStationCopy, edit.Title())
	assert.Equal(t, addStationCopy, add.Title())
}
