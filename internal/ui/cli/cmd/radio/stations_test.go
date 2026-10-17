// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// TestSessionStationsClosed covers a session's stations failing once its database is closed.
func TestSessionStationsClosed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	sess := openSession(t, t.TempDir())
	require.NoError(t, sess.Close())

	keeper := sessionStations{sess: sess}

	_, err := keeper.ImportStations(ctx, []stations.Entry{{Name: "x", URL: "http://radio.example/x"}})
	require.Error(t, err)

	_, err = keeper.AddStation(ctx, "x", "http://radio.example/x", stations.Details{})
	require.Error(t, err)
	require.Error(t, keeper.RemoveStation(ctx, "x"))
}

// TestWithKeeper covers the stations a command works on: a session of its own while no gofi
// runs, and the running gofi while one serves the data directory's socket.
func TestWithKeeper(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	alone := t.TempDir()

	require.NoError(t, withKeeper(ctx, alone, func(_ context.Context, keeper stationKeeper) error {
		_, ok := keeper.(sessionStations)
		assert.True(t, ok, "no gofi runs")

		return nil
	}))

	running := t.TempDir()
	ipctest.Serve(t, running, ipcmocks.NewMockKeeper(t))

	require.NoError(t, withKeeper(ctx, running, func(_ context.Context, keeper stationKeeper) error {
		_, ok := keeper.(sessionStations)
		assert.False(t, ok, "the running gofi keeps the stations")

		return nil
	}))
}
