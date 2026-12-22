// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

// rig is a watcher over fakes, with what it reported and logged.
type rig struct {
	// watcher is the watcher under test.
	watcher *Watcher
	// index records the rescans.
	index *fakeIndexer
	// cfg holds the settings.
	cfg *fakeSettings
	// fs is the notifier.
	fs *fakeNotifier
	// statuses records the statuses.
	statuses *recorder
	// log holds what the watcher logged.
	log *syncBuffer
	// network holds the folders on a network file system.
	network map[string]bool
	// kinds guards network, which a test changes while the watcher reads it.
	kinds sync.Mutex
}

// newRig returns a watcher over fakes of the music folders roots, watched, with checks every 15
// minutes. The folders in network lie on a network file system.
//
// Parameters:
//   - roots: the music folders.
//   - network: the folders on a network file system.
//
// Returns:
//   - *rig: the watcher and its fakes.
func newRig(roots []string, network ...string) *rig {
	log := &syncBuffer{buf: bytes.Buffer{}, mu: sync.Mutex{}}
	logger := zerolog.New(log)
	cfg := &fakeSettings{changes: make(chan struct{}), roots: roots, poll: 15, watch: true}
	r := &rig{
		index:    &fakeIndexer{cfg: cfg},
		cfg:      cfg,
		fs:       newFakeNotifier(),
		statuses: &recorder{},
		log:      log,
		network:  map[string]bool{},
		kinds:    sync.Mutex{},
	}

	for _, root := range network {
		r.network[root] = true
	}

	r.watcher = New(&Options{Indexer: r.index, Settings: r.cfg, Log: &logger, Report: r.statuses.report})
	r.watcher.open = func() (notifier, error) { return r.fs, nil }
	r.watcher.network = func(path string) (bool, error) {
		if _, err := os.Stat(path); err != nil {
			return false, err
		}

		r.kinds.Lock()
		defer r.kinds.Unlock()

		return r.network[path], nil
	}

	return r
}

// start runs the watcher until the returned stop, which waits for it to return.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(): stops the watcher.
func (r *rig) start(t *testing.T) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		r.watcher.Run(ctx)
	}()

	return func() {
		cancel()
		<-done
	}
}

// change changes the settings and signals it.
//
// Parameters:
//   - change: makes the change.
func (r *rig) change(change func(s *fakeSettings)) {
	r.cfg.set(change)
	r.cfg.changes <- struct{}{}
}

// musicFolder returns a music folder holding Artist/Album with one file.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the folder.
func musicFolder(t *testing.T) string {
	t.Helper()

	root := filepath.Join(t.TempDir(), "music")
	album := filepath.Join(root, "Artist", "Album")

	require.NoError(t, os.MkdirAll(album, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(album, "01 a.flac"), []byte("x"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".hidden", "deep"), 0o700))

	return root
}

// countOf returns how many times text shows in a log.
//
// Parameters:
//   - log: the log.
//   - text: the text to count.
//
// Returns:
//   - int: the count.
func countOf(log, text string) int {
	return strings.Count(log, text)
}

// mkdir creates a folder and the folders above it.
//
// Parameters:
//   - path: the folder.
//
// Returns:
//   - error: the failure to create it.
func mkdir(path string) error {
	return os.MkdirAll(path, 0o700)
}

// onShare sets whether a folder lies on a network file system.
//
// Parameters:
//   - path: the folder.
//   - share: whether it lies on one.
func (r *rig) onShare(path string, share bool) {
	r.kinds.Lock()
	defer r.kinds.Unlock()

	r.network[path] = share
}

// minutes returns n minutes.
//
// Parameters:
//   - n: the number of minutes.
//
// Returns:
//   - time.Duration: the duration.
func minutes(n int) time.Duration {
	return time.Duration(n) * time.Minute
}
