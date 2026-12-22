// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"cmp"
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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

	// The subtests run after this function returns. The cleanup closes the folder when they end.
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
			name: "changed", known: map[string]indexed{path: {version: stamp{size: 1, mtime: 1}, probed: true, tagsRead: true}},
			want: &job{rel: "a.flac", path: path, existed: true},
		},
		{
			name: "unprobed", known: map[string]indexed{path: {version: same, probed: false, tagsRead: true}},
			want: &job{rel: "a.flac", path: path, existed: true, refresh: refresh{header: true}},
		},
		{
			name: "tags unread", known: map[string]indexed{path: {version: same, probed: true, tagsRead: false}},
			want: &job{rel: "a.flac", path: path, existed: true, refresh: refresh{tags: true}},
		},
		{
			name: "both unread", known: map[string]indexed{path: {version: same}},
			want: &job{rel: "a.flac", path: path, existed: true, refresh: refresh{header: true, tags: true}},
		},
		{
			name: "unchanged", known: map[string]indexed{path: {version: same, probed: true, tagsRead: true}},
			unchanged: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			jobs := make(chan job, 1)
			walk := newWalker(root, heldEntries(t, root, tt.known), jobs, func(string) bool { return true }, func() {})

			require.NoError(t, walk.queue(t.Context(), dir, "a.flac", entries["a.flac"]))
			close(jobs)

			queued, ok := <-jobs
			if tt.want == nil {
				assert.False(t, ok, "nothing is queued")
			} else {
				assert.Equal(t, *tt.want, queued)
			}

			assert.Equal(t, tt.unchanged, walk.unchanged)
			assert.Empty(t, walk.index.gone, "the file's own entry is not gone")
		})
	}

	t.Run("vanished", func(t *testing.T) {
		t.Parallel()

		if runtime.GOOS == "windows" {
			t.Skip("Windows keeps a file's details from the listing of its folder")
		}

		walk := newWalker(root, heldEntries(t, root, nil), make(chan job), func(string) bool { return true }, func() {})

		require.NoError(t, walk.queue(t.Context(), dir, "gone.flac", entries["gone.flac"]))
		assert.Len(t, walk.errors, 1)
	})

	t.Run("folder", func(t *testing.T) {
		t.Parallel()

		walk := newWalker(root, heldEntries(t, root, nil), make(chan job), func(string) bool { return true }, func() {})

		jobs := make(chan job, 1)
		walk.jobs = jobs

		require.NoError(t, walk.visit(t.Context(), dir, "folder.flac", entries["folder.flac"], nil))
		assert.Empty(t, jobs, "a folder is not queued")
	})

	t.Run("symlinks", func(t *testing.T) {
		t.Parallel()

		jobs := make(chan job, 1)
		walk := newWalker(root, heldEntries(t, root, nil), jobs, func(string) bool { return true }, func() {})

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

		walk := newWalker(root, heldEntries(t, root, nil), make(chan job), func(string) bool { return true }, func() {})

		require.ErrorIs(t, walk.queue(ctx, dir, "a.flac", entries["a.flac"]), context.Canceled)
	})
}

// TestInPathOrder covers the order a folder's entries are visited in, which is that of the paths
// under them, where a separator follows a folder's name.
func TestInPathOrder(t *testing.T) {
	t.Parallel()

	names := []string{"a", "a b", "a!", "a-b", "a.b", "a.flac", "a0", "aa", "A", "b", "ab", "a\\b", "Ω", "a(1)", "a~"}

	entries := make([]fs.DirEntry, 0, 3*len(names))

	for _, name := range names {
		entries = append(entries, namedEntry{name: name, dir: false}, namedEntry{name: name + "x", dir: true},
			namedEntry{name: name + "/dir", dir: true})
	}

	// A folder and a file cannot share a name, so each name is one or the other.
	for i, entry := range entries {
		named, _ := entry.(namedEntry)

		named.name = filepath.Base(named.name)
		entries[i] = named
	}

	key := func(entry fs.DirEntry) string {
		if entry.IsDir() {
			return entry.Name() + string(filepath.Separator)
		}

		return entry.Name()
	}

	want := slices.Clone(entries)
	slices.SortStableFunc(want, func(a, b fs.DirEntry) int { return cmp.Compare(key(a), key(b)) })

	got := slices.Clone(entries)
	slices.Reverse(got)
	slices.SortStableFunc(got, inPathOrder)

	wantKeys, gotKeys := make([]string, 0, len(want)), make([]string, 0, len(got))
	for i := range want {
		wantKeys, gotKeys = append(wantKeys, key(want[i])), append(gotKeys, key(got[i]))
	}

	assert.Equal(t, wantKeys, gotKeys)

	deluxe, album := namedEntry{name: "Album (Deluxe)", dir: true}, namedEntry{name: "Album", dir: true}
	assert.Negative(t, inPathOrder(deluxe, album), "a space sorts before the separator")
	assert.Positive(t, inPathOrder(album, deluxe))
	assert.Negative(t, inPathOrder(namedEntry{name: "Album", dir: false}, deluxe), "a file's path ends with its name")
	assert.Zero(t, inPathOrder(album, album))
}

// TestWalkInPathOrder covers the order a walk comes to the files of a folder whose names start
// alike.
//
// That is the order of their full paths, byte by byte, which is the order the index lists them in.
// Hidden files and folders, and files the scanner does not read, are passed over.
func TestWalkInPathOrder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	files := []string{
		"Album/01.flac", "Album (Deluxe)/01.flac", "Album.flac", "Album0/01.flac", "Album-live/01.flac",
		"a b/x.flac", "a/x.flac", "a.flac", "a0.flac", "B/x.flac", "Ω/x.flac", "a/b c/y.flac", "a/b/y.flac", "a/b.flac",
	}
	skipped := []string{".hidden/x.flac", "a/.x.flac", "a/notes.txt"}

	for _, rel := range append(slices.Clone(files), skipped...) {
		path := filepath.Join(root, filepath.FromSlash(rel))

		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte("audio"), 0o600))
	}

	dir, err := os.OpenRoot(root)
	require.NoError(t, err)

	defer func() { _ = dir.Close() }()

	jobs := make(chan job, len(files))
	walk := newWalker(root, heldEntries(t, root, nil), jobs, func(name string) bool {
		return filepath.Ext(name) == ".flac"
	}, func() {})

	require.NoError(t, walk.walk(t.Context(), dir))
	close(jobs)

	walked, want := make([]string, 0, len(files)), make([]string, 0, len(files))

	for queued := range jobs {
		walked = append(walked, queued.path)
	}

	for _, rel := range files {
		want = append(want, filepath.Join(root, filepath.FromSlash(rel)))
	}

	slices.Sort(want)

	assert.Equal(t, want, walked)
	assert.Empty(t, walk.errors)
}

// namedEntry is a folder's entry of which a test tells the name and the kind alone.
type namedEntry struct {
	// name is the entry's name.
	name string
	// dir reports whether the entry is a folder.
	dir bool
}

// Name returns the entry's name.
//
// Returns:
//   - string: the name.
func (e namedEntry) Name() string { return e.name }

// IsDir reports whether the entry is a folder.
//
// Returns:
//   - bool: whether it is.
func (e namedEntry) IsDir() bool { return e.dir }

// Type returns the mode of a folder or of a regular file.
//
// Returns:
//   - fs.FileMode: the mode bits.
func (e namedEntry) Type() fs.FileMode {
	if e.dir {
		return fs.ModeDir
	}

	return 0
}

// Info returns nothing, since no test reads it.
//
// Returns:
//   - fs.FileInfo: always nil.
//   - error: always [fs.ErrInvalid].
func (namedEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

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

// heldEntries returns the entries of a new index filled with tracks of a music folder.
//
// Parameters:
//   - t: the test.
//   - root: the music folder.
//   - known: what the index records about each track, by path, or nil for an empty index.
//
// Returns:
//   - *entries: the entries for the whole folder, in a store of their own.
func heldEntries(t *testing.T, root string, known map[string]indexed) *entries {
	t.Helper()

	db := newStore(t)

	require.NoError(t, db.Write(t.Context(), func(tx *sql.Tx) error {
		for path, held := range known {
			_, err := tx.ExecContext(t.Context(), `
				INSERT INTO tracks (root, path, size, mtime, codec, title, probed, tags_read)
				VALUES (?, ?, ?, ?, 'flac', 'Track', ?, ?)`,
				root, []byte(path), held.version.size, held.version.mtime, held.probed, held.tagsRead)
			if err != nil {
				return err
			}
		}

		return nil
	}))

	return New(db).entriesUnder(root, ".")
}
