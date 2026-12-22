// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// The extension of a theme file, the largest size gofi reads, and the prefix of a home path.
const (
	// FileExt is the extension of a theme file in gofi TOML.
	FileExt = ".toml"
	// maxFileSize is the size of the largest theme file that gofi reads, in bytes, far above the
	// few kilobytes theme files have.
	maxFileSize = 1 << 20
	// homePrefix starts a path in the user's home directory. Windows also takes a backslash in it.
	homePrefix = "~/"
)

// errTooLarge is returned for a theme file larger than gofi reads.
var errTooLarge = errors.New("theme file is too large")

// ReadCapped reads a theme file of at most 1 MiB.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - []byte: the file.
//   - error: a failure for a file larger than 1 MiB, or the read failure.
func ReadCapped(path string) ([]byte, error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read theme: %w", err)
	}

	defer func() { _ = in.Close() }()

	data, err := io.ReadAll(io.LimitReader(in, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("read theme: %w", err)
	}

	if len(data) > maxFileSize {
		return nil, fmt.Errorf("read theme %s: %w", filepath.Base(path), errTooLarge)
	}

	return data, nil
}

// ExpandHome puts the user's home directory in place of a path's leading ~/.
//
// Parameters:
//   - path: the path.
//
// Returns:
//   - string: the path, with the home directory in place of ~/.
//   - error: the failure to find the home directory.
func ExpandHome(path string) (string, error) {
	if len(path) < len(homePrefix) || path[0] != '~' || !os.IsPathSeparator(path[1]) {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the home directory: %w", err)
	}

	return filepath.Join(home, path[len(homePrefix):]), nil
}
