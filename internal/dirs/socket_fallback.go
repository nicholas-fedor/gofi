// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux || darwin

package dirs

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// tempDir returns the private directory in the system's temporary directory that holds the control
// socket when the runtime directory is too deep for one.
//
// It is named for the user, such as /tmp/gofi-1000. Linux and macOS have one, because there the
// commands that connect to the socket also check that the instance at its other end is the same
// user's.
//
// Returns:
//   - string: the directory.
func tempDir() string {
	return filepath.Join(os.TempDir(), appName+"-"+strconv.Itoa(os.Getuid()))
}

// ownerOf returns the owner of a file.
//
// Parameters:
//   - info: the file's information, from [os.Lstat].
//
// Returns:
//   - int: the owner's uid.
//   - bool: whether the file system reports an owner.
func ownerOf(info fs.FileInfo) (int, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}

	return int(stat.Uid), true
}
