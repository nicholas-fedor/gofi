// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"fmt"
	"os"
)

// OpenRegular opens a file for reading only when it is a regular file.
//
// It opens without waiting. A named pipe or a device is then refused rather than holding up the
// open until something writes to it. That holds for one in a music folder and for one put in a
// file's place since the scan.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - *[os.File]: the file. The caller closes it.
//   - error: an error for a file that is not a regular file, or the open failure.
func OpenRegular(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|openNoWait, 0)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller says what it opened.
	}

	return regularOnly(file, path)
}

// OpenRegularIn opens a file in a folder for reading, confined to the folder. It opens without
// waiting and keeps the file only when it is a regular file. A named pipe or a device is then
// refused rather than holding up the open.
//
// Parameters:
//   - dir: the folder.
//   - rel: the file's path relative to the folder.
//
// Returns:
//   - *[os.File]: the file. The caller closes it.
//   - error: an error for a file that is not a regular file, or the open failure.
func OpenRegularIn(dir *os.Root, rel string) (*os.File, error) {
	file, err := dir.OpenFile(rel, os.O_RDONLY|openNoWait, 0)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller says what it opened.
	}

	return regularOnly(file, rel)
}

// regularOnly returns an open file when it is a regular file, and closes it otherwise.
//
// Parameters:
//   - file: the file.
//   - name: its name, for the failure.
//
// Returns:
//   - *[os.File]: the file.
//   - error: an error for a file that is not a regular file, or the stat failure.
func regularOnly(file *os.File, name string) (*os.File, error) {
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return nil, err //nolint:wrapcheck // The caller says what it opened.
	}

	if !info.Mode().IsRegular() {
		_ = file.Close()

		return nil, fmt.Errorf("open %q: %w", name, errNotRegular)
	}

	return file, nil
}
