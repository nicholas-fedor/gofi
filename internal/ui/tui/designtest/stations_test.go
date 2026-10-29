// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// TestStations covers the fake recording each add, update, removal, read and import. It covers
// the fake answering with its playlist and counting every import added. It also covers the fake
// failing as it is told to.
func TestStations(t *testing.T) {
	t.Parallel()

	editor := NewStations()
	editor.Playlist = ImportPlaylist()

	details := stations.Details{Genre: "jazz", Country: "", Codec: "", Homepage: "", UUID: "", Kbps: 0, Variable: false}
	added, err := editor.AddStation(t.Context(), "FIP", "https://fip.example", details)
	require.NoError(t, err)
	assert.Equal(t, "FIP", added.Name)

	change := stations.Change{Name: "FIP", URL: "https://fip.example", Genre: "", Country: "FR"}
	_, err = editor.UpdateStation(t.Context(), "FIP", change)
	require.NoError(t, err)
	require.NoError(t, editor.RemoveStation(t.Context(), "FIP"))

	read, err := editor.ReadPlaylist(t.Context(), ImportPath)
	require.NoError(t, err)
	assert.Len(t, read, 6)

	tally, err := editor.ImportStations(t.Context(), read[:2])
	require.NoError(t, err)
	assert.Equal(t, stations.Tally{Added: 2, Skipped: 0}, tally)

	editor.AddErr, editor.UpdateErr, editor.RemoveErr, editor.ReadErr, editor.ImportErr = errTest, errTest, errTest,
		errTest, errTest

	_, err = editor.AddStation(t.Context(), "x", "y", details)
	require.ErrorIs(t, err, errTest)
	_, err = editor.UpdateStation(t.Context(), "x", change)
	require.ErrorIs(t, err, errTest)
	require.ErrorIs(t, editor.RemoveStation(t.Context(), "x"), errTest)

	_, err = editor.ReadPlaylist(t.Context(), "x")
	require.ErrorIs(t, err, errTest)

	_, err = editor.ImportStations(t.Context(), nil)
	require.ErrorIs(t, err, errTest)

	assert.Equal(t, []string{"FIP=https://fip.example", "x=y"}, editor.Added)
	assert.Equal(t, StationUpdate{Was: "FIP", Change: change}, editor.Updates[0])
	assert.Equal(t, []string{"FIP", "x"}, editor.Removed)
	assert.Equal(t, []string{ImportPath, "x"}, editor.Reads)
	assert.Len(t, editor.Imported, 2)
}
