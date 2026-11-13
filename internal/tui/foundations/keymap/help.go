// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keymap

// Group is one titled group of keys in the help overlay, such as GLOBAL.
type Group struct {
	// Title is the heading of the group.
	Title string
	// Entries are the keys of the group, one per row.
	Entries []Entry
}

// Entry is one row of the help overlay: the keys as the help shows them, what they do, and the
// key presses they stand for.
type Entry struct {
	// Caps are the keys as the help shows them, such as "n  p".
	Caps string
	// Text says what the keys do.
	Text string
	// Keys are the key presses the entry stands for, as bubbletea's Key.String names them.
	Keys []string
}
