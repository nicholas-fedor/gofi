// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package watch

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// onNetwork reports whether a folder lies on a network or FUSE file system, by the type statfs
// names.
//
// Parameters:
//   - path: the folder.
//
// Returns:
//   - bool: whether the folder is on a network or FUSE file system.
//   - error: the statfs failure, such as a folder that is not there.
func onNetwork(path string) (bool, error) {
	var stat unix.Statfs_t

	err := unix.Statfs(path, &stat)
	if err != nil {
		return false, fmt.Errorf("statfs %s: %w", path, err)
	}

	// The type is a 32-bit magic number, held in a signed field as wide as a word, so its low 32
	// bits are the number on every architecture.
	return networkMagic(int64(uint32(stat.Type))), nil //nolint:gosec // See above.
}
