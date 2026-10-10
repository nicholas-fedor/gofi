// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
)

// TestScanFolders covers the scan gofi library scan asks the running gofi for: the music folders
// scanned with their progress, a second scan refused while one runs, the first run's scan
// refused alike, and no music folders to scan when none are set and the OS music folder is not
// there.
func TestScanFolders(t *testing.T) {
	t.Parallel()

	setup, _, tree := setupFixture(t)
	ctx := t.Context()

	require.NoError(t, setup.KeepFolders(ctx, []string{tree}))

	reports := 0

	res, err := setup.scanFolders(ctx, func(int, int) { reports++ })
	require.NoError(t, err)
	assert.Positive(t, res.Added)
	assert.Equal(t, res.Added+res.Failed, reports, "one report per audio file")
	assert.False(t, setup.scanning.Load(), "the scan let go of its turn")

	setup.scanning.Store(true)

	_, err = setup.scanFolders(ctx, func(int, int) { t.Error("no scan runs") })
	require.ErrorIs(t, err, errScanning)

	_, err = setup.Scan(ctx)
	require.ErrorIs(t, err, errScanning)

	setup.scanning.Store(false)

	res, err = setup.Scan(ctx)
	require.NoError(t, err)
	assert.Positive(t, res.Unchanged, "the first run's scan counts nothing first")

	require.NoError(t, setup.KeepFolders(ctx, nil))

	_, err = setup.scanFolders(ctx, func(int, int) {})
	require.ErrorIs(t, err, library.ErrNoFolders, "the test's OS music folder is not there")
}
