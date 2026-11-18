// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import "github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"

// Current returns the theme under the cursor of the theme list.
//
// Returns:
//   - *theme.Theme: the theme.
//   - bool: false when the list is empty.
func (s *State) Current() (*theme.Theme, bool) {
	if s.list.Cursor >= len(s.choices) {
		return nil, false
	}

	return s.choices[s.list.Cursor].theme, true
}
