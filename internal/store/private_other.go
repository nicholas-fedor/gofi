// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !unix

package store

// tighten leaves a file alone where the OS has no Unix permission bits. On Windows a file takes
// the access list of its folder, which in the user's profile admits no other user.
//
// Parameters:
//   - _: the file.
//
// Returns:
//   - bool: always false.
//   - error: always nil.
func tighten(_ string) (bool, error) {
	return false, nil
}
