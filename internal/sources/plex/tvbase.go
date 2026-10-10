// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package plex

// TVBase returns the address of plex.tv, which gofi signs in to Plex through and asks for an
// account's servers.
//
// Returns:
//   - string: [DefaultTV].
func TVBase() string {
	return DefaultTV
}
