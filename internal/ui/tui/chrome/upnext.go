// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

// UpNextRowZone is a row of the mini player's up next list.
type UpNextRowZone struct {
	// Index is the entry's position in the up next list.
	Index int
}

// UpNextPanelZone is an entry of the Up next panel of wide windows.
type UpNextPanelZone struct {
	// ID is the entry's ID in the queue.
	ID uint64
	// Rows is how many entries the panel shows, which bounds how far the wheel scrolls it.
	Rows int
}
