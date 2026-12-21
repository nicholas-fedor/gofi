// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package e2eenv

// Read returns the overrides of a release build, which has none, whatever the environment says.
//
// Returns:
//   - Overrides: the zero Overrides.
func Read() Overrides {
	return Overrides{}
}
