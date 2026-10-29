// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

// dirEntry is a walk entry of a test.
type dirEntry struct {
	// name is the entry's name.
	name string
	// dir reports whether it is a folder.
	dir bool
}

// Name returns the entry's name.
func (e dirEntry) Name() string { return e.name }

// IsDir reports whether the entry is a folder.
func (e dirEntry) IsDir() bool { return e.dir }

// Type returns the entry's type bits.
func (e dirEntry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}

	return 0
}

// Info returns no file info, which no test reads.
func (e dirEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

// TestPassEntry covers the entries a walk that watches folders passes over: files, folders
// under the start that cannot be read, and hidden folders. It also covers the start's failure
// ending the walk.
func TestPassEntry(t *testing.T) {
	t.Parallel()

	start := filepath.Join("/music")

	// tests lists each entry with whether the walk passes over it and what it returns.
	tests := []struct {
		// err is what the walk returns for the entry.
		err error
		// walkErr is the walk's failure to read the entry.
		walkErr error
		// entry is the entry.
		entry dirEntry
		// name names the case.
		name string
		// path is the entry's path.
		path string
		// pass reports whether the walk passes over it.
		pass bool
	}{
		{name: "start", path: start, entry: dirEntry{name: "music", dir: true}},
		{name: "start fails", path: start, walkErr: os.ErrPermission, err: os.ErrPermission, pass: true},
		{name: "unreadable", path: filepath.Join(start, "a"), walkErr: os.ErrPermission, pass: true},
		{name: "file", path: filepath.Join(start, "a.flac"), entry: dirEntry{name: "a.flac"}, pass: true},
		{name: "hidden", path: filepath.Join(start, ".a"), entry: dirEntry{name: ".a", dir: true}, err: fs.SkipDir, pass: true},
		{name: "hidden start", path: filepath.Join("/.music"), entry: dirEntry{name: ".music", dir: true}},
		{name: "folder", path: filepath.Join(start, "a"), entry: dirEntry{name: "a", dir: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			from := start
			if tt.name == "hidden start" {
				from = tt.path
			}

			pass, err := passEntry(from, tt.path, tt.entry, tt.walkErr)
			assert.Equal(t, tt.pass, pass)
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

// TestLimitReached covers the failures taken for the watch limit, wrapped or not.
func TestLimitReached(t *testing.T) {
	t.Parallel()

	assert.True(t, limitReached(fmt.Errorf("watch: %w", syscall.ENOSPC)))
	assert.True(t, limitReached(syscall.EMFILE))
	assert.False(t, limitReached(syscall.EACCES))
	assert.False(t, limitReached(nil))
}

// TestRootOf covers finding the music folder of a path: the deepest of nested folders, and none
// for a folder whose name only starts with a music folder's.
func TestRootOf(t *testing.T) {
	t.Parallel()

	l := newLoop(newRig(nil).watcher, nil)
	l.plan.roots = []string{"/music", "/music/jazz"}

	root, ok := l.rootOf("/music/jazz/a.flac")
	assert.True(t, ok)
	assert.Equal(t, "/music/jazz", root)

	root, ok = l.rootOf("/music/rock")
	assert.True(t, ok)
	assert.Equal(t, "/music", root)

	_, ok = l.rootOf("/music2/a.flac")
	assert.False(t, ok)

	assert.True(t, within("/music", "/music"))
	assert.False(t, within("/musicx", "/music"))
}
