// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/watch"
)

// The indexer rescans the folders a watch requests.
var _ watch.Indexer = (*Indexer)(nil)

// TestIndexerRescans covers the rescans a watch requests:
//   - a whole rescan that indexes the folder tells Progress how far it came and Scanned that the
//     index changed. It logs its counts with the files that failed, each at warn.
//   - one that finds nothing new says nothing changed, and logs the same failures at debug.
//   - a rescan of a folder that was removed tells Scanned the index changed.
//   - a folder that cannot be opened is missing.
//   - a failed rescan returns its error.
func TestIndexerRescans(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	log := zerolog.New(&logs)
	indexer, heard, _, tree := indexerFixture(t, func(opts *IndexerOptions) { opts.Log = &log })

	missing, err := indexer.ScanAll(t.Context(), []string{tree})
	require.NoError(t, err)
	assert.Empty(t, missing)
	assert.Equal(t, meterReport{percent: 0, running: true}, heard.progress[0])
	assert.Equal(t, []bool{true}, heard.scanned)
	assert.Contains(t, logs.String(), "rescanned the music folders")
	assert.Contains(t, logs.String(), `"failed":1`, "the fixture's broken flac")
	assert.Contains(t, logs.String(), `"level":"warn"`, "a full rescan's failures show at the default level")
	assert.Contains(t, logs.String(), "could not index a file")
	assert.Contains(t, logs.String(), "broken.flac")

	heard.scanned = nil

	logs.Reset()

	_, err = indexer.ScanAll(t.Context(), []string{tree})
	require.NoError(t, err)
	assert.Empty(t, heard.scanned, "nothing changed")
	assert.Contains(t, logs.String(), "broken.flac")
	assert.NotContains(t, logs.String(), `"level":"warn"`, "a failure found again is logged at debug")

	require.NoError(t, os.RemoveAll(filepath.Join(tree, "Björk")))
	missing, err = indexer.ScanDirs(t.Context(), tree, []string{filepath.Join(tree, "Björk")})
	require.NoError(t, err)
	assert.Empty(t, missing)
	assert.Equal(t, []bool{true}, heard.scanned)

	gone := filepath.Join(filepath.Dir(tree), "unmounted")

	missing, err = indexer.ScanDirs(t.Context(), gone, []string{gone})
	require.NoError(t, err)
	assert.Equal(t, []string{gone}, missing, "a folder that cannot be opened is missing")

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	require.True(t, indexer.turn.take())
	_, err = indexer.ScanAll(canceled, []string{tree})
	require.ErrorIs(t, err, context.Canceled)

	_, err = indexer.ScanDirs(canceled, tree, []string{tree})
	require.ErrorIs(t, err, context.Canceled)
	indexer.turn.done()

	logs.Reset()
	many := source.ScanResult{Errors: []error{os.ErrPermission}, Missing: nil, Failed: 4}
	indexer.logFailures(&many, scanFailures{files: nil, more: 0}, zerolog.WarnLevel)
	assert.Contains(t, logs.String(), os.ErrPermission.Error())
	assert.Contains(t, logs.String(), `"level":"warn"`, "a full rescan's failures show at the default level")
	assert.Contains(t, logs.String(), `"more":3`, "the failures past the errors the result keeps")

	_ = indexer.remember(&many)

	logs.Reset()
	indexer.logFailures(&many, indexer.remember(&many), zerolog.WarnLevel)
	assert.Contains(t, logs.String(), `"more":3`)
	assert.NotContains(t, logs.String(), `"level":"warn"`, "the same failures and count are logged at debug")

	assert.False(t, changedIndex(&source.ScanResult{Errors: nil, Missing: nil, Unchanged: 3}))
	assert.True(t, changedIndex(&source.ScanResult{Errors: nil, Missing: nil, Removed: 1}))
}

// TestIndexerWatched covers a watch of the music folders over the indexer, whether the folder is in
// the settings or is the OS music folder used when they are empty.
//
// The watch reports that it watches the folder and rescans it once. It sees an album copied in, and
// stops with its context.
func TestIndexerWatched(t *testing.T) {
	t.Parallel()

	// tests maps each case to whether the folder is in the settings rather than the OS music
	// folder.
	tests := map[string]bool{"set": true, "os music folder": false}

	for name, set := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			indexer, changed, tree := watchedIndexer(t)
			if set {
				require.NoError(t, indexer.KeepFolders(t.Context(), []string{tree}))
			} else {
				indexer.music = tree
			}

			statuses := make(chan source.WatchStatus, 16)
			log := zerolog.Nop()
			ctx, cancel := context.WithCancel(t.Context())
			watcher := watch.New(&watch.Options{
				Indexer: indexer, Settings: indexer.cfg, Log: &log,
				Report: func(status source.WatchStatus) { statuses <- status },
			})
			done := make(chan struct{})

			go func() {
				defer close(done)

				watcher.Run(ctx)
			}()

			select {
			case status := <-statuses:
				assert.Equal(t, source.WatchStatus{
					Folders: []source.WatchedFolder{{Root: tree, State: source.FolderWatched}}, PollEvery: 0, Watching: true,
				}, status)
			case <-time.After(10 * time.Second):
				t.Fatal("no watch")
			}

			changed("startup rescan", 1)

			album := filepath.Join(tree, "Portishead", "Dummy")
			angel, err := os.ReadFile(filepath.Join(tree, "Massive Attack", "Mezzanine", "01 Angel.flac"))
			require.NoError(t, err)
			require.NoError(t, os.MkdirAll(album, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(album, "01 Mysterons.flac"), angel, 0o600))

			changed("rescan of the new album", 2)

			cancel()
			<-done
		})
	}
}

// watchedIndexer returns an indexer of the fixture's folder, with no music folder kept, and a wait
// for the changes of the index its Scanned hears of.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Indexer: the indexer.
//   - func(string, int): waits until Scanned heard want changes of the index.
//   - string: the fixture's folder.
func watchedIndexer(t *testing.T) (*Indexer, func(what string, want int), string) {
	t.Helper()

	var (
		mu      sync.Mutex
		changes int
	)

	indexer, _, _, tree := indexerFixture(t, func(opts *IndexerOptions) {
		opts.Progress = nil
		opts.Scanned = func(changed bool) {
			mu.Lock()
			defer mu.Unlock()

			if changed {
				changes++
			}
		}
	})

	changed := func(what string, want int) {
		t.Helper()

		assert.Eventually(t, func() bool {
			mu.Lock()
			defer mu.Unlock()

			return changes >= want
		}, 10*time.Second, 10*time.Millisecond, what)
	}

	return indexer, changed, tree
}
