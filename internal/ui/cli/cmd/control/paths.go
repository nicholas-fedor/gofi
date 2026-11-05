// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// absolutePaths turns command arguments into absolute paths. A leading ~ is the home directory.
// The running gofi finds each path, and turns a folder into the audio files under it.
//
// Parameters:
//   - args: files and folders.
//
// Returns:
//   - []string: the absolute paths, in argument order.
//   - error: the home or working directory lookup failure.
func absolutePaths(args []string) ([]string, error) {
	paths := make([]string, 0, len(args))

	for _, arg := range args {
		path, err := absolute(arg)
		if err != nil {
			return nil, err
		}

		paths = append(paths, path)
	}

	return paths, nil
}

// absolute resolves a leading ~ and makes arg absolute.
//
// Parameters:
//   - arg: the path as typed.
//
// Returns:
//   - string: the absolute path.
//   - error: the home or working directory lookup failure.
func absolute(arg string) (string, error) {
	if arg == "~" || strings.HasPrefix(arg, "~"+string(filepath.Separator)) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home directory: %w", err)
		}

		arg = filepath.Join(home, arg[1:])
	}

	path, err := filepath.Abs(arg)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", arg, err)
	}

	return path, nil
}
