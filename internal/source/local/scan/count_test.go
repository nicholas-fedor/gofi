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
)

// TestCount covers counting the fixture tree as a scan would read it:
//   - every audio file but the hidden one and the notes.
//   - each folder given once.
//   - a missing folder reported and left out.
//   - nothing written to the index.
func TestCount(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	missing := filepath.Join(t.TempDir(), "gone")

	found, err := NewScanner(db).Count(t.Context(), []string{root, missing})
	require.NoError(t, err)
	assert.Equal(t, 5, found.Files)
	assert.Equal(t, []string{missing}, found.Missing)

	assert.Empty(t, indexedTracks(t, db), "counting indexes nothing")
}

// TestCountSymlinks covers counting symlinks as a scan reads them: one to a file inside the
// folder counts, while one to a file outside the folder and one to a folder do not. The count
// matches the files [Scanner.Files] lists, so a scan's progress reaches its end.
func TestCountSymlinks(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	loose := filepath.Join(root, "Loose")
	outside := filepath.Join(t.TempDir(), "outside.flac")

	require.NoError(t, os.WriteFile(outside, []byte("audio"), 0o600))
	require.NoError(t, os.Symlink("broken.flac", filepath.Join(loose, "linked.flac")))
	require.NoError(t, os.Symlink(outside, filepath.Join(loose, "out.flac")))
	require.NoError(t, os.Symlink(root, filepath.Join(loose, "folder.flac")))

	found, err := NewScanner(db).Count(t.Context(), []string{root})
	require.NoError(t, err)

	files, err := NewScanner(db).Files(t.Context(), root)
	require.NoError(t, err)

	assert.Equal(t, 6, found.Files)
	assert.Len(t, files, found.Files)
}

// TestCountCanceled covers a count whose context is already canceled, which returns
// [context.Canceled].
func TestCountCanceled(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewScanner(db).Count(ctx, []string{root})
	require.ErrorIs(t, err, context.Canceled)
}

// TestFiles covers listing the audio files a scan of a folder would read, in name order: every
// file but the hidden one and the notes. A symlink to a file inside the folder is listed under
// its own path, and one to a file outside the folder is not. A file only ffmpeg reads is left
// out without ffmpeg. A folder that cannot be opened fails.
func TestFiles(t *testing.T) {
	t.Parallel()

	db, root := newLibrary(t)
	loose := filepath.Join(root, "Loose")

	require.NoError(t, os.Symlink("broken.flac", filepath.Join(loose, "linked.flac")))
	require.NoError(t, os.Symlink(filepath.Join(t.TempDir(), "outside.flac"), filepath.Join(loose, "out.flac")))
	require.NoError(t, os.WriteFile(filepath.Join(loose, "tone.m4a"), nil, 0o600))

	files, err := NewScanner(db).Files(t.Context(), root)
	require.NoError(t, err)

	rel := make([]string, 0, len(files))
	for _, file := range files {
		inside, relErr := filepath.Rel(root, file)
		require.NoError(t, relErr)

		rel = append(rel, filepath.ToSlash(inside))
	}

	assert.Equal(t, []string{
		"Björk/Homogenic/02 Jóga.ogg", "Loose/broken.flac", "Loose/linked.flac", "Loose/untagged demo.wav",
		"Massive Attack/Mezzanine/01 Angel.flac", "Massive Attack/Mezzanine/03 Teardrop.mp3",
	}, rel)

	_, err = NewScanner(db).Files(t.Context(), filepath.Join(root, "gone"))
	require.Error(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = NewScanner(db).Files(ctx, root)
	require.ErrorIs(t, err, context.Canceled)
}
