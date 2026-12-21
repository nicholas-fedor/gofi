// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// failingSettings fails the read of one key.
type failingSettings struct {
	// fakeSettings answers the other keys.
	*fakeSettings

	// key is the key whose read fails.
	key string
}

// Get fails for the failing key.
//
// Parameters:
//   - ctx: bounds the read.
//   - key: the setting.
//
// Returns:
//   - settings.Value: the value of another key.
//   - error: a fake failure for the failing key.
func (s failingSettings) Get(ctx context.Context, key string) (settings.Value, error) {
	if key == s.key {
		return settings.Value{}, errFake
	}

	return s.fakeSettings.Get(ctx, key)
}

// TestReadPlan covers reading the library settings. They give the folders the indexer names, the
// watch, and the minutes between checks, at least one. It also covers the failure of each read,
// which includes the setting's key.
func TestReadPlan(t *testing.T) {
	t.Parallel()

	cfg := &fakeSettings{roots: []string{"/a"}, poll: 0, watch: true}

	got, err := readPlan(t.Context(), cfg, &fakeIndexer{cfg: cfg})
	require.NoError(t, err)
	assert.Equal(t, plan{roots: []string{"/a"}, poll: time.Minute, watch: true}, got, "at least a minute")

	for _, key := range []string{settings.LocalPathsKey, settings.LocalWatchKey, settings.LocalPollKey} {
		failing := failingSettings{fakeSettings: cfg, key: key}
		_, err = readPlan(t.Context(), failing, &fakeIndexer{cfg: failing})
		require.ErrorIs(t, err, errFake)
		assert.Contains(t, err.Error(), key)
	}
}

// TestStatus covers how the folders are said to be kept current:
//   - nothing while watching is off or there is no folder.
//   - checked on a timer while any folder is.
//   - watched otherwise.
func TestStatus(t *testing.T) {
	t.Parallel()

	l := newLoop(newRig(nil).watcher, nil)

	assert.Equal(t, source.WatchStatus{PollEvery: 0, Watching: false}, brief(l.status()))

	l.plan = plan{roots: []string{"/a", "/b"}, poll: minutes(15), watch: false}
	assert.Equal(t, source.WatchStatus{PollEvery: 0, Watching: false}, brief(l.status()))

	l.plan.watch = true
	assert.Equal(t, source.WatchStatus{PollEvery: 0, Watching: true}, brief(l.status()))

	l.polled["/b"] = true
	assert.Equal(t, source.WatchStatus{PollEvery: minutes(15), Watching: false}, brief(l.status()))
}

// TestStatusFolders covers whether each music folder is watched, checked on a timer, or missing, in
// the order the settings list them.
//
// It also covers no folders while watching is off. Statuses that differ in a folder alone are not
// the same, so the change is reported.
func TestStatusFolders(t *testing.T) {
	t.Parallel()

	l := newLoop(newRig(nil).watcher, nil)
	l.plan = plan{roots: []string{"/a", "/b", "/c"}, poll: minutes(15), watch: true}

	assert.Equal(t, []source.WatchedFolder{
		{Root: "/a", State: source.FolderWatched}, {Root: "/b", State: source.FolderWatched}, {Root: "/c", State: source.FolderWatched},
	}, l.status().Folders)

	before := l.status()
	l.polled["/b"], l.polled["/c"], l.missing["/c"] = true, true, true

	assert.Equal(t, []source.WatchedFolder{
		{Root: "/a", State: source.FolderWatched}, {Root: "/b", State: source.FolderPolled}, {Root: "/c", State: source.FolderMissing},
	}, l.status().Folders)
	assert.False(t, sameStatus(before, l.status()))
	assert.True(t, sameStatus(l.status(), l.status()))

	shifted := l.status()
	shifted.Folders[0].State = source.FolderPolled
	assert.False(t, sameStatus(shifted, l.status()), "a folder alone tells two statuses apart")

	l.plan.watch = false
	assert.Nil(t, l.status().Folders)
}
