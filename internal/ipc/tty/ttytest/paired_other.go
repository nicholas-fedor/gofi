// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package ttytest

import (
	"os"
	"testing"
)

// paired reports whether side is the terminal that control controls. Only Linux tells a
// pseudo-terminal's number from its controlling side, so elsewhere every pair counts as one.
//
// Returns:
//   - bool: true.
func paired(testing.TB, *os.File, *os.File) bool {
	return true
}
