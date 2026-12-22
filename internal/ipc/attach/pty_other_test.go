// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package attach

import (
	"os"
	"testing"
)

// ptyPaired reports whether side is the terminal that control controls. Only Linux tells a
// pseudo-terminal's number from its controlling side, so elsewhere every pair counts as one.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - bool: true.
func ptyPaired(t *testing.T, _, _ *os.File) bool {
	t.Helper()

	return true
}
