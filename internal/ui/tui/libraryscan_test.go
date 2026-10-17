// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/store"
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
	meter := newScanMeter(func(tea.Msg) {}, func(int, int) { reports++ })

	res, err := setup.scanFolders(ctx, meter)
	require.NoError(t, err)
	assert.Positive(t, res.Added)
	assert.Equal(t, res.Added+res.Failed, reports, "one report per audio file")
	require.True(t, setup.scanning.take(), "the scan let go of its turn")

	_, err = setup.scanFolders(ctx, newScanMeter(func(tea.Msg) { t.Error("no scan runs") }, nil))
	require.ErrorIs(t, err, errScanning)

	_, err = setup.Scan(ctx)
	require.ErrorIs(t, err, errScanning)

	setup.scanning.done()

	res, err = setup.Scan(ctx)
	require.NoError(t, err)
	assert.Positive(t, res.Unchanged, "the first run's scan counts nothing first")

	require.NoError(t, setup.KeepFolders(ctx, nil))

	_, err = setup.scanFolders(ctx, meter)
	require.ErrorIs(t, err, local.ErrNoFolders, "the test's OS music folder is not there")
}

// TestScanAll covers the whole rescan gofi starts itself: it waits for the scan that holds the
// turn rather than being refused, has nothing to do when a scan that ended meanwhile covered the
// same folders, scans folders that scan did not cover, and stops waiting with its context.
func TestScanAll(t *testing.T) {
	t.Parallel()

	setup, _, tree := setupFixture(t)
	ctx := t.Context()

	var sent []tea.Msg

	meter := newScanMeter(func(msg tea.Msg) { sent = append(sent, msg) }, nil)
	ended := setup.fulls.Load()

	// Another scan covers the folder before the rescan's turn comes.
	_, err := setup.fullScan(ctx, []string{tree}, nil)
	require.NoError(t, err)

	res, err := setup.scanAllSince(ctx, []string{tree}, meter, ended)
	require.NoError(t, err)
	assert.Equal(t, local.Result{}, res, "the scan that ended covered the folder")
	assert.Empty(t, sent, "the card shows no scan")

	other := filepath.Join(filepath.Dir(tree), "other")
	require.NoError(t, os.MkdirAll(other, 0o700))
	require.True(t, setup.scanning.take())

	waited := make(chan error, 1)

	go func() {
		res, err = setup.scanAll(ctx, []string{tree, other}, meter)
		waited <- err
	}()

	setup.scanning.done()

	require.NoError(t, <-waited)
	assert.Positive(t, res.Unchanged, "the folders the last scan did not cover are scanned")
	assert.Contains(t, sent, scanProgressMsg{percent: 0, running: true})

	canceled, cancel := context.WithCancel(ctx)
	cancel()

	require.True(t, setup.scanning.take())

	_, err = setup.scanAll(canceled, []string{tree}, meter)
	require.ErrorIs(t, err, context.Canceled, "a wait for the turn ends with its context")

	_, err = setup.scanDirs(canceled, tree, []string{tree})
	require.ErrorIs(t, err, context.Canceled)

	setup.scanning.done()
}

// TestScanDirs covers the rescan of a folder a watch saw go away, which drops its tracks and
// keeps the others.
func TestScanDirs(t *testing.T) {
	t.Parallel()

	setup, db, tree := setupFixture(t)
	ctx := t.Context()

	_, err := setup.fullScan(ctx, []string{tree}, nil)
	require.NoError(t, err)

	before := countTracks(t, db)

	gone := filepath.Join(tree, "Björk")
	require.NoError(t, os.RemoveAll(gone))

	res, err := setup.scanDirs(ctx, tree, []string{gone})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Removed, "the fixture's Björk folder holds one track")
	assert.Equal(t, before-1, countTracks(t, db))
}

// countTracks returns how many tracks the index holds.
func countTracks(t *testing.T, db *store.Store) int {
	t.Helper()

	var n int

	require.NoError(t, db.Read().QueryRowContext(t.Context(), "SELECT COUNT(*) FROM tracks").Scan(&n))

	return n
}
