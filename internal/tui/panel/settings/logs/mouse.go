// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package logs

// Click takes a click on one of the section's zones, choosing the filter of a pill or putting the
// cursor on an entry.
//
// Parameters:
//   - tag: the zone's tag.
//
// Returns:
//   - bool: whether the zone was the section's.
func (s *State) Click(tag any) bool {
	switch tag := tag.(type) {
	case FilterZone:
		s.SetFilter(tag.Filter)
	case RowZone:
		s.list.Point(tag.At, s.rows, len(s.shown))
	default:
		return false
	}

	return true
}

// Scroll moves the list a step of the wheel, with the cursor kept on its entry.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
func (s *State) Scroll(key string) {
	s.list.Wheel(key, s.rows, len(s.shown))
}
