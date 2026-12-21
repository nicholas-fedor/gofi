// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// othersMode holds the permission bits of the group and of everyone else.
const othersMode = 0o077

// tighten takes the group's and everyone else's permissions off a file, so only its owner can read
// it.
//
// Parameters:
//   - path: the file, which may not exist.
//
// Returns:
//   - bool: whether the mode changed.
//   - error: the failure to read or change the mode.
func tighten(path string) (bool, error) {
	info, err := os.Lstat(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("read mode: %w", err)
	case !info.Mode().IsRegular() || info.Mode().Perm()&othersMode == 0:
		return false, nil
	default:
		// The file is there and others may read it.
	}

	err = os.Chmod(path, info.Mode().Perm()&^othersMode)
	if err != nil {
		return false, fmt.Errorf("change mode: %w", err)
	}

	return true, nil
}
