// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	radioflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/radio"
)

// TestRemoveStation covers removing a station while no gofi runs, and a station that does not
// exist refused.
func TestRemoveStation(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addStation(ctx, &out, data, "Drone Zone", "https://ice.somafm.com/dronezone-128-mp3",
		&radioflags.AddFlags{}))

	out.Reset()
	require.NoError(t, removeStation(ctx, &out, data, "Drone Zone"))
	assert.Equal(t, "Removed Drone Zone.\n", out.String())
	assert.Contains(t, listed(t, data), "No stations yet")

	require.ErrorIs(t, removeStation(ctx, &out, data, "nope"), stations.ErrNoStation)
}

// TestRemoveStationWithInstance covers radio remove while gofi runs: the running gofi removes
// the station, and a refusal of the running gofi reads as its own message.
func TestRemoveStationWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	sess := ipctest.ServeStations(t, data, ipcmocks.NewMockKeeper(t))

	_, err := stations.NewLibrary(sess.Store).AddStation(t.Context(), "Drone Zone",
		"https://ice.somafm.com/dronezone-128-mp3", stations.Details{})
	require.NoError(t, err)

	var out bytes.Buffer

	require.NoError(t, removeStation(t.Context(), &out, data, "Drone Zone"))
	assert.Equal(t, "Removed Drone Zone.\n", out.String())

	_, err = stations.Find(t.Context(), sess.Store, "Drone Zone")
	require.ErrorIs(t, err, stations.ErrNoStation)

	err = removeStation(t.Context(), &out, data, "nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), stations.ErrNoStation.Error())
}
