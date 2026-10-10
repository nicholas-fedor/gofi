// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package browser

// defaultServers returns the servers gofi uses in place of the ones DNS names: none, so DNS
// finds them.
//
// Returns:
//   - []string: nil.
func defaultServers() []string {
	return nil
}
