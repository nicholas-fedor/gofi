// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWalkerQueue covers what the walker does with each file:
//   - a new file and a changed one are read whole.
//   - an unchanged one that was probed and had its loudness tags read is skipped.
//   - an unchanged one that lacks either has only that read.
//   - a file that vanished is an error.
//   - a folder is passed over.
//   - a symlink is followed inside the folder and nowhere else.
func TestWalkerQueue(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.flac"), []byte("audio"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(root, "folder.flac"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, "gone.flac"), []byte("audio"), 0o600))
	require.NoError(t, os.Symlink("a.flac", filepath.Join(root, "inside.flac")))
	require.NoError(t, os.Symlink(filepath.Join(t.TempDir(), "x.flac"), filepath.Join(root, "outside.flac")))

	entries := dirEntries(t, root)
	require.NoError(t, os.Remove(filepath.Join(root, "gone.flac")))

	info, err := os.Stat(filepath.Join(root, "a.flac"))
	require.NoError(t, err)

	path := filepath.Join(root, "a.flac")
	same := stamp{size: info.Size(), mtime: info.ModTime().UnixNano()}

	dir, err := os.OpenRoot(root)
	require.NoError(t, err)

	// The subtests run after this function returns, so the folder closes when they end.
	t.Cleanup(func() { _ = dir.Close() })

	// tests lists each index entry for a.flac, or none, and the job the walker queues for it.
	tests := []struct {
		// name names the case.
		name string
		// known is the index's entries.
		known map[string]indexed
		// want is the job queued, or nil for none.
		want *job
		// unchanged is how many files the walker counts as unchanged.
		unchanged int
	}{
		{
			name: "new", known: map[string]indexed{},
			want: &job{rel: "a.flac", path: path, existed: false},
		},
		{
			name: "changed", known: map[string]indexed{path: {version: stamp{size: 1, mtime: 1}, probed: true, gainRead: true}},
			want: &job{rel: "a.flac", path: path, existed: true},
		},
		{
			name: "unprobed", known: map[string]indexed{path: {version: same, probed: false, gainRead: true}},
			want: &job{rel: "a.flac", path: path, existed: true, refresh: refresh{header: true}},
		},
		{
			name: "gain unread", known: map[string]indexed{path: {version: same, probed: true, gainRead: false}},
			want: &job{rel: "a.flac", path: path, existed: true, refresh: refresh{gain: true}},
		},
		{
			name: "both unread", known: map[string]indexed{path: {version: same}},
			want: &job{rel: "a.flac", path: path, existed: true, refresh: refresh{header: true, gain: true}},
		},
		{
			name: "unchanged", known: map[string]indexed{path: {version: same, probed: true, gainRead: true}},
			unchanged: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			jobs := make(chan job, 1)
			walk := newWalker(root, tt.known, jobs, func(string) bool { return true }, func() {})

			require.NoError(t, walk.queue(t.Context(), dir, "a.flac", entries["a.flac"]))
			close(jobs)

			queued, ok := <-jobs
			if tt.want == nil {
				assert.False(t, ok, "nothing is queued")
			} else {
				assert.Equal(t, *tt.want, queued)
			}

			assert.Equal(t, tt.unchanged, walk.unchanged)
			assert.True(t, walk.seen[path])
		})
	}

	t.Run("vanished", func(t *testing.T) {
		t.Parallel()

		walk := newWalker(root, map[string]indexed{}, make(chan job), func(string) bool { return true }, func() {})

		require.NoError(t, walk.queue(t.Context(), dir, "gone.flac", entries["gone.flac"]))
		assert.Len(t, walk.errors, 1)
	})

	t.Run("folder", func(t *testing.T) {
		t.Parallel()

		walk := newWalker(root, map[string]indexed{}, make(chan job), func(string) bool { return true }, func() {})

		require.NoError(t, walk.visit(t.Context(), dir, "folder.flac", entries["folder.flac"], nil))
		assert.Empty(t, walk.seen)
	})

	t.Run("symlinks", func(t *testing.T) {
		t.Parallel()

		jobs := make(chan job, 1)
		walk := newWalker(root, map[string]indexed{}, jobs, func(string) bool { return true }, func() {})

		require.NoError(t, walk.visit(t.Context(), dir, "inside.flac", entries["inside.flac"], nil))
		close(jobs)

		queued := <-jobs
		assert.Equal(t, "inside.flac", queued.rel, "a link inside the folder is followed")

		require.NoError(t, walk.visit(t.Context(), dir, "outside.flac", entries["outside.flac"], nil))
		assert.Len(t, walk.errors, 1, "a link out of the folder is an error")
	})

	t.Run("canceled", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		walk := newWalker(root, map[string]indexed{}, make(chan job), func(string) bool { return true }, func() {})

		require.ErrorIs(t, walk.queue(ctx, dir, "a.flac", entries["a.flac"]), context.Canceled)
	})
}

// dirEntries returns the entries of a folder by name.
//
// Parameters:
//   - t: the test.
//   - dir: the folder.
//
// Returns:
//   - map[string]fs.DirEntry: the entries.
func dirEntries(t *testing.T, dir string) map[string]fs.DirEntry {
	t.Helper()

	list, err := os.ReadDir(dir)
	require.NoError(t, err)

	entries := make(map[string]fs.DirEntry, len(list))
	for _, entry := range list {
		entries[entry.Name()] = entry
	}

	return entries
}
