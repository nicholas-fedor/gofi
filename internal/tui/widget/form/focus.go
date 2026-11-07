// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Focus is the order the controls of a form take focus in, and the control that has it.
type Focus struct {
	// At is the control in focus.
	At int
	// Count is how many controls take focus.
	Count int
}

// Move handles the keys that move the focus: tab and down to the next control, and shift+tab
// and up to the one before.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key moved the focus.
func (r *Focus) Move(key string) bool {
	switch key {
	case keymap.NextFocus, keymap.Down:
		r.Next()
	case keymap.PrevFocus, keymap.Up:
		r.Prev()
	default:
		return false
	}

	return true
}

// Next moves the focus to the next control, from the last one back to the first.
func (r *Focus) Next() {
	r.At = (r.At + 1) % max(r.Count, 1)
}

// Prev moves the focus to the control before, from the first one round to the last.
func (r *Focus) Prev() {
	r.At = (r.At - 1 + max(r.Count, 1)) % max(r.Count, 1)
}
