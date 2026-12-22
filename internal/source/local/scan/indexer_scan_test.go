// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestIndexerScanAll covers the whole rescan gofi starts itself:
//   - it waits for the scan that has the turn rather than being refused.
//   - it has nothing to do when a scan that ended meanwhile covered the same folders.
//   - it scans folders that scan did not cover.
//   - it stops waiting with its context.
func TestIndexerScanAll(t *testing.T) {
	t.Parallel()

	indexer, heard, _, tree := indexerFixture(t, nil)
	ctx := t.Context()

	progress := newMeter(indexer.progress, nil)
	ended := indexer.fulls.Load()

	// Another scan covers the folder before the rescan's turn comes.
	_, err := indexer.fullScan(ctx, []string{tree}, nil)
	require.NoError(t, err)

	res, err := indexer.scanWholeSince(ctx, []string{tree}, progress, ended)
	require.NoError(t, err)
	assert.Equal(t, source.ScanResult{}, res, "the scan that ended covered the folder")
	assert.Empty(t, heard.progress, "the card shows no scan")

	other := filepath.Join(filepath.Dir(tree), "other")
	require.NoError(t, os.MkdirAll(other, 0o700))
	require.True(t, indexer.turn.take())

	waited := make(chan error, 1)

	go func() {
		res, err = indexer.scanWhole(ctx, []string{tree, other}, progress)
		waited <- err
	}()

	indexer.turn.done()

	require.NoError(t, <-waited)
	assert.Positive(t, res.Unchanged, "the folders the last scan did not cover are scanned")
	assert.Contains(t, heard.progress, meterReport{percent: 0, running: true})

	canceled, cancel := context.WithCancel(ctx)
	cancel()

	require.True(t, indexer.turn.take())

	_, err = indexer.scanWhole(canceled, []string{tree}, progress)
	require.ErrorIs(t, err, context.Canceled, "a wait for the turn ends with its context")

	_, err = indexer.scanPaths(canceled, tree, []string{tree})
	require.ErrorIs(t, err, context.Canceled)

	indexer.turn.done()
}

// TestIndexerScanDirs covers the rescan of a folder a watch saw go away, which drops its tracks and
// keeps the others.
func TestIndexerScanDirs(t *testing.T) {
	t.Parallel()

	indexer, _, db, tree := indexerFixture(t, nil)
	ctx := t.Context()

	_, err := indexer.fullScan(ctx, []string{tree}, nil)
	require.NoError(t, err)

	before := trackCount(t, db)

	gone := filepath.Join(tree, "Björk")
	require.NoError(t, os.RemoveAll(gone))

	res, err := indexer.scanPaths(ctx, tree, []string{gone})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Removed, "the fixture's Björk folder holds one track")
	assert.Equal(t, before-1, trackCount(t, db))
}

// TestMeter covers how far a whole scan has come. It is told once as the scan starts, once per
// change of its percentage, and once as it ends, and hands each step on. A count that found no file
// is at the end at once.
func TestMeter(t *testing.T) {
	t.Parallel()

	var (
		reports []meterReport
		steps   int
	)

	report := func(percent int, running bool) {
		reports = append(reports, meterReport{percent: percent, running: running})
	}

	progress := newMeter(report, func(int, int) { steps++ })

	progress.begin()
	progress.step(1, 3)
	progress.step(1, 3)
	progress.step(3, 3)
	progress.step(4, 3)
	progress.end()

	assert.Equal(t, []meterReport{
		{percent: 0, running: true},
		{percent: 33, running: true},
		{percent: 100, running: true},
		{percent: 100, running: false},
	}, reports)
	assert.Equal(t, 4, steps)

	reports = nil
	progress = newMeter(report, nil)

	progress.begin()
	progress.step(0, 0)
	assert.Equal(t, meterReport{percent: 100, running: true}, reports[len(reports)-1])
}

// trackCount returns the number of rows in the tracks table.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - int: the count.
func trackCount(t *testing.T, db *store.Store) int {
	t.Helper()

	var n int
	require.NoError(t, db.Read().QueryRowContext(t.Context(),
		"SELECT count(*) FROM tracks").Scan(&n))

	return n
}
