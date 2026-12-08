// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// stuckReader returns a reader that blocks on one file until the test ends, as a read on a share
// that stopped answering does. It reads every other file as a scan does.
//
// Parameters:
//   - t: the test, whose end releases the blocked read.
//   - scanner: the scanner whose reads the reader replaces.
//   - stuck: the full path of the file whose read blocks.
//
// Returns:
//   - func(context.Context, *os.Root, job) (Track, error): the reader.
func stuckReader(t *testing.T, scanner *Scanner, stuck string) func(context.Context, *os.Root, job) (local.Track, error) {
	t.Helper()

	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	return func(ctx context.Context, dir *os.Root, queued job) (local.Track, error) {
		if queued.path == stuck {
			<-release

			return local.Track{}, nil
		}

		return scanner.read(ctx, dir, queued)
	}
}

// TestReadWithin covers the wait for one file:
//   - a read that finishes in time gives its track.
//   - one that is still blocked at the deadline fails with errStalled.
//   - one whose scan ends first fails with the scan's error.
func TestReadWithin(t *testing.T) {
	t.Parallel()

	scanner := &Scanner{
		db: nil, ffmpeg: nil, progress: nil, reader: nil, fileDeadline: 20 * time.Millisecond, workers: 1,
	}
	scanner.reader = stuckReader(t, scanner, "/music/stuck.flac")

	quick := &Scanner{
		db: nil, ffmpeg: nil, progress: nil, fileDeadline: time.Minute, workers: 1,
		reader: func(context.Context, *os.Root, job) (local.Track, error) { return local.Track{Title: "quick"}, nil },
	}

	track, err := quick.readWithin(t.Context(), nil, job{rel: "quick.flac", path: "/music/quick.flac"})
	require.NoError(t, err)
	assert.Equal(t, "quick", track.Title)

	_, err = scanner.readWithin(t.Context(), nil, job{rel: "stuck.flac", path: "/music/stuck.flac"})
	require.ErrorIs(t, err, errStalled)
	require.ErrorContains(t, err, "/music/stuck.flac")

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	scanner.fileDeadline = time.Minute

	_, err = scanner.readWithin(ctx, nil, job{rel: "stuck.flac", path: "/music/stuck.flac"})
	require.ErrorIs(t, err, context.Canceled)
}

// TestScanStalled covers a scan in which one changed file's read stalls. The scan stops the
// folder and lists it as missing. It reports the stall and keeps every indexed track under the
// folder. Stopping the folder spares the scan a wait on each file of a share that stopped
// answering.
func TestScanStalled(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	require.Positive(t, scan(t, db, root).Added)

	before := indexedTracks(t, db)

	stuck := filepath.Join(root, "Massive Attack", "Mezzanine", "01 Angel.flac")
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(stuck, later, later))

	scanner := New(db)
	scanner.fileDeadline = 50 * time.Millisecond
	scanner.reader = stuckReader(t, scanner, stuck)

	res, err := scanner.Scan(t.Context(), []string{root})
	require.NoError(t, err)
	assert.Equal(t, []string{root}, res.Missing)
	require.NotEmpty(t, res.Errors)
	require.ErrorIs(t, res.Errors[len(res.Errors)-1], errStalled)
	assert.Positive(t, res.Failed)
	assert.Zero(t, res.Removed)
	assert.Len(t, indexedTracks(t, db), len(before), "the folder's tracks are kept")
}
