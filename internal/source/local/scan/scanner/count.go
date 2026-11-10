// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Count walks music folders and counts the audio files a scan of them would read, by the same
// rules. Hidden files and folders are skipped, and so are files no decoder reads. A symlink
// counts only when it leads to a file inside its music folder. Count opens no file and writes
// nothing, so it answers quickly enough to count while the user types a folder. A subfolder that
// cannot be read is left out of the count.
//
// Parameters:
//   - ctx: stops the walk.
//   - roots: the folders.
//
// Returns:
//   - source.FileCount: the files found, and the folders that could not be opened.
//   - error: the cancellation of ctx.
func (s *Scanner) Count(ctx context.Context, roots []string) (source.FileCount, error) {
	found := source.FileCount{Missing: nil, Files: 0}

	for _, root := range roots {
		files, err := s.countRoot(ctx, root)
		if err != nil {
			return source.FileCount{}, err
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

		read, readErr := audioFile(dir, rel, entry, s.playable)
		if read {
			files++
		}

		if errors.Is(readErr, fs.SkipDir) {
			return readErr
		}

		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("count %s: %w", root, err)
	}

	return files, nil
}

// Files lists the audio files a scan of root would read, by the same rules as [Scanner.Count],
// in name order. A symlink to a file inside root is listed under its own path, as a scan indexes
// it. A subfolder that cannot be read is left out.
//
// Parameters:
//   - ctx: stops the walk.
//   - root: the folder.
//
// Returns:
//   - []string: the files' absolute paths.
//   - error: the failure to open or read root, or the cancellation of ctx.
func (s *Scanner) Files(ctx context.Context, root string) ([]string, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", root, err)
	}

	defer dir.Close()

	var files []string

	err = fs.WalkDir(dir.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if walkErr != nil {
			if rel == "." {
				return walkErr
			}

			return nil
		}

		read, readErr := audioFile(dir, rel, entry, s.playable)
		if read {
			files = append(files, filepath.Join(root, filepath.FromSlash(rel)))
		}

		if errors.Is(readErr, fs.SkipDir) {
			return readErr
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", root, err)
	}

	return files, nil
}
