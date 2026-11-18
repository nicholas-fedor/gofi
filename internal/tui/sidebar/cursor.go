// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sidebar

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Cursor is the sidebar's cursor, the row it is on among the rows [Values.Targets] returns.
type Cursor struct {
	// at is the position of the row under the cursor among the rows it stops on.
	at int
}

// At returns the position of the row under the cursor, which [Values.Cursor] takes while the
// sidebar has focus.
//
// Returns:
//   - int: the row's position among the rows the cursor stops on.
func (c *Cursor) At() int {
	return c.at
}

// Key moves the cursor with the list keys, and returns the row under it on enter.
//
// The caller does what a click on the returned row does.
//
// Parameters:
//   - key: the key press.
//   - targets: the rows the cursor stops on, as [Values.Targets] returns them.
//
// Returns:
//   - any: the zone of the row under the cursor on enter, or nil.
//   - bool: whether the key was the cursor's to handle.
func (c *Cursor) Key(key string, targets []any) (any, bool) {
	switch {
	case key == keymap.Enter:
		return targets[min(c.at, len(targets)-1)], true
	case paging.Moves(key):
		c.at = paging.Moved(c.at, len(targets), len(targets), key)

		return nil, true
	default:
		return nil, false
	}
}

// Open puts the cursor on the open view's row, or on the first row when targets has none.
//
// Parameters:
//   - targets: the rows the cursor stops on, as [Values.Targets] returns them.
//   - tab: the number of the open view.
func (c *Cursor) Open(targets []any, tab int) {
	c.at = max(slices.Index(targets, any(ViewZone{Number: tab})), 0)
}

// OpenSettings puts the cursor on the Settings row, which selects while the Settings view shows.
//
// Parameters:
//   - targets: the rows the cursor stops on, as [Values.Targets] returns them.
func (c *Cursor) OpenSettings(targets []any) {
	c.at = max(slices.Index(targets, any(SettingsZone{})), 0)
}
