// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// TestWithStations covers the stations a command works on. While no gofi runs, it works on a
// session's library of its own. While one serves the data directory's socket, it works on the
// running gofi's.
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
	ipctest.ServeStations(t, running)

	require.NoError(t, withStations(ctx, running, func(_ context.Context, svc stations.Service) error {
		_, ok := svc.(stations.Remote)
		assert.True(t, ok, "the running gofi keeps the stations")

		return nil
	}))
}

// TestNewFinder covers the finder asking radio-browser.info and remembering its searches in the
// radio search file of gofi's cache directory.
func TestNewFinder(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	finder, err := newFinder(&root.Flags{DataDir: data})
	require.NoError(t, err)
	assert.NotNil(t, finder.Client)

	resolved, err := dirs.Resolve(data)
	require.NoError(t, err)
	assert.Equal(t, resolved.RadioSearch(), finder.Memory)
}
