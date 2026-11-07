// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e && !linux

package terminal

import "os"

// lineMode names how the pseudo-terminal's line discipline takes input. Only Linux reads it, so
// elsewhere the mode is unknown.
//
// Returns:
//   - string: "unknown".
func lineMode(*os.File) string {
	return "unknown"
}
