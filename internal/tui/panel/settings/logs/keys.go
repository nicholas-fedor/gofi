// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press while the section has the focus. The list keys move the cursor among
// the entries, and left and right step the filter. It reads the entries logged since first.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the section used the key.
func (s *State) Key(key string) bool {
	s.Read()

	switch {
	case key == keymap.Left || key == keymap.ListLeft:
		s.SetFilter(max(s.filter-1, FilterErrors))
	case key == keymap.Right || key == keymap.ListRight:
		s.SetFilter(min(s.filter+1, FilterAll))
	case paging.Moves(key):
		s.list.Cursor = paging.Moved(s.list.Cursor, len(s.shown), s.rows, key)
		s.list.Show(s.rows, len(s.shown))
	default:
		return false
	}

	return true
}
