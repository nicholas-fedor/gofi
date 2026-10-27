// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package watch

// onNetwork reports every folder as local outside Linux, where gofi watches every folder.
//
// Returns:
//   - bool: false.
//   - error: nil.
func onNetwork(string) (bool, error) {
	return false, nil
}
