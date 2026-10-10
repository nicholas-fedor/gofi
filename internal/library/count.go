// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"io/fs"
	"os"
)

// FileCount is what a quick walk of music folders found.
type FileCount struct {
	// Missing lists the folders that could not be opened, in the order given.
	Missing []string
	// Files is how many audio files a scan would read.
	Files int
}

// Count walks music folders and counts the audio files a scan of them would read, by the same
// rules: hidden files and folders are skipped, and so are files no decoder reads. It reads no
// file and writes nothing, so it answers quickly enough to count while the user types a
// folder. A subfolder that cannot be read is left out of the count.
//
// Parameters:
//   - ctx: stops the walk.
//   - roots: the folders.
//
// Returns:
//   - FileCount: the files found, and the folders that could not be opened.
//   - error: the cancellation of ctx.
func (s *Scanner) Count(ctx context.Context, roots []string) (FileCount, error) {
	found := FileCount{Missing: nil, Files: 0}

	for _, root := range roots {
		files, err := s.countRoot(ctx, root)
		if err != nil {
			return FileCount{}, err
		}

		if files < 0 {
			found.Missing = append(found.Missing, root)

			continue
		}

		found.Files += files
	}

	return found, nil
}

// countRoot counts the audio files under one folder.
//
// Parameters:
//   - ctx: stops the walk.
//   - root: the folder.
//
// Returns:
//   - int: the number of files, or -1 when the folder could not be opened.
//   - error: the cancellation of ctx.
func (s *Scanner) countRoot(ctx context.Context, root string) (int, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return -1, nil
	}

	defer dir.Close()

	files := 0

	err = fs.WalkDir(dir.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if walkErr != nil {
			return nil //nolint:nilerr // An unreadable subfolder is left out, as a scan leaves it.
		}

		stop, result := skip(rel, entry, s.playable)
		if !stop {
			files++
		}

		return result
	})
	if err != nil {
		return 0, fmt.Errorf("count %s: %w", root, err)
	}

	return files, nil
}
