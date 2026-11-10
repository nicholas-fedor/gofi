// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package watch

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// File system types that statfs names, of the file systems whose changes made on other hosts
// raise no watch events, so gofi checks their folders on a timer.
const (
	// magicNFS is NFS.
	magicNFS = 0x6969
	// magicCIFS is CIFS, the kernel's SMB client before SMB2.
	magicCIFS = 0xFF534D42
	// magicSMB2 is the kernel's SMB2 and SMB3 client.
	magicSMB2 = 0xFE534D42
	// magicFUSE is FUSE, which sshfs, rclone and the like mount through.
	magicFUSE = 0x65735546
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

// networkMagic reports whether statfs's type of a file system is one whose folders gofi checks
// on a timer rather than watches.
//
// Parameters:
//   - magic: the type, as statfs names it.
//
// Returns:
//   - bool: whether the file system is a network or FUSE one.
func networkMagic(magic int64) bool {
	switch magic {
	case magicNFS, magicCIFS, magicSMB2, magicFUSE:
		return true
	default:
		return false
	}
}
