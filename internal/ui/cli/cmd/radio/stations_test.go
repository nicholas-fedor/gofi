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

// TestWithStations covers the stations a command works on: a session's library of its own while
// no gofi runs, and the running gofi while one serves the data directory's socket.
func TestWithStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	alone := t.TempDir()

	require.NoError(t, withStations(ctx, alone, func(_ context.Context, svc stations.Service) error {
		_, ok := svc.(*stations.Library)
		assert.True(t, ok, "no gofi runs")

		return nil
	}))

	running := t.TempDir()
	ipctest.ServeStations(t, running, ipcmocks.NewMockKeeper(t))

	require.NoError(t, withStations(ctx, running, func(_ context.Context, svc stations.Service) error {
		_, ok := svc.(stations.Remote)
		assert.True(t, ok, "the running gofi keeps the stations")

		return nil
	}))
}
