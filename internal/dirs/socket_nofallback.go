// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux && !darwin

package dirs

import (
	"io/fs"
)

// tempDir returns no directory, so the control socket always stays in the runtime directory.
//
// On Windows that directory is in the user's profile. A temporary directory can be shared with
// other users, and the commands that connect to the socket check the user at its other end only on
// Linux and macOS.
//
// Returns:
//   - string: always "".
func tempDir() string {
	return ""
}

// ownerOf reports no owner, which gofi reads as a uid only on Linux and macOS.
//
// Parameters:
//   - _: the file's information.
//
// Returns:
//   - int: always 0.
//   - bool: always false.
func ownerOf(_ fs.FileInfo) (int, bool) {
	return 0, false
}
