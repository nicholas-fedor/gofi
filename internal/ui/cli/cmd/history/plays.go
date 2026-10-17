// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import "github.com/nicholas-fedor/gofi/internal/ui/format"

// plays counts plays in words.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - string: such as 1 play or 1,046 plays.
func plays(n int) string {
	return format.Count(n, "play", "plays")
}
