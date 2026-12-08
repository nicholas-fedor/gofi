// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// TestSubmit covers the calls the dialogs start:
//   - an add with the name, the genre and the country trimmed, as the fields give them.
//   - a save under the station's old name.
//   - the Edit station dialog's Remove, which asks for the remove dialog of the station as the
//     dialog opened on it.
func TestSubmit(t *testing.T) {
	t.Parallel()

	editor := radio.NewStations()
	owner := new(int)
	call := kind.Call{Owner: owner, Method: kindName, Gen: 1}

	assert.Nil(t, added(editor).Remove, "an add removes nothing")

	d := newAdd(deps(t, editor))
	for _, typed := range []string{" FIP ", "https://fip.example/live", " Jazz ", " fr ", "https://fip.example/logo.png"} {
		d.Paste(typed)
		d.Key(keymap.NextFocus, "")
	}

	cmd, _ := d.Click(designtest.Control(t, d, addStationCopy))
	require.NotNil(t, cmd)
	assert.Equal(t, addedMsg{Err: nil, Owner: d, Gen: 1}, cmd())
	assert.Equal(t, []string{"FIP=https://fip.example/live"}, editor.Added)
	assert.Equal(t, stations.Details{
		Genre: "Jazz", Country: "fr", Codec: "", Homepage: "", Logo: "https://fip.example/logo.png", UUID: "", Kbps: 0,
		Variable: false,
	}, editor.Details[0])

	station := ntsRadio()
	edit := edited(editor, &station)

	msg := edit.Submit(t.Context(), call, &signin.Inputs{Text: map[string]string{
		fieldName: "NTS Radio 1", fieldURL: station.URL, fieldGenre: "Eclectic", fieldCountry: "UK", fieldLogo: "",
	}, Secrets: nil, SignInAgain: false})
	assert.Equal(t, savedMsg{Err: nil, Owner: owner, Gen: 1}, msg)
	assert.Equal(t, radio.StationUpdate{Was: "NTS Radio 1", Change: stations.Change{
		Name: "NTS Radio 1", URL: station.URL, Genre: "Eclectic", Country: "UK", Logo: "",
	}}, editor.Updates[0], "an empty logo clears it")

	station.Name = "renamed after the dialog opened"

	require.NotNil(t, edit.Remove)
	assert.Equal(t, removeAskMsg{station: ntsRadio()}, edit.Remove())
}

// TestCalls covers the add and the save of a station returning the dialog that asked and the
// call's number. The dialog then takes in its current call alone. Each ends the call with its
// failure and links no account.
func TestCalls(t *testing.T) {
	t.Parallel()

	d := &stationDialog{}

	current, mine := dialog.Claim(d, 2, addedMsg{Err: nil, Owner: d, Gen: 2})
	assert.True(t, current)
	assert.True(t, mine)

	current, mine = dialog.Claim(d, 2, savedMsg{Err: nil, Owner: d, Gen: 1})
	assert.False(t, current, "an earlier save is dropped")
	assert.True(t, mine)

	account, err := addedMsg{Err: errSpec, Owner: d, Gen: 1}.End()
	assert.Empty(t, account)
	require.ErrorIs(t, err, errSpec)

	account, err = savedMsg{Err: nil, Owner: d, Gen: 1}.End()
	assert.Empty(t, account)
	assert.NoError(t, err)
}
