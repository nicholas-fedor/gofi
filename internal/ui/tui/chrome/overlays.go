// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

// HelpCloseZone covers the window while the help overlay shows, so any click closes it.
type HelpCloseZone struct{}

// ToastZone is a toast, which a click dismisses.
type ToastZone struct {
	// Index is the toast's place in the stack, oldest first.
	Index int
}

// ToastTag returns the zone of a toast, for the stack to mark its toasts with.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first.
//
// Returns:
//   - any: the toast's [ToastZone].
func ToastTag(index int) any {
	return ToastZone{Index: index}
}
