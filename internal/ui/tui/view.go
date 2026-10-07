// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import "github.com/nicholas-fedor/gofi/internal/library"

// view is the TUI state that is not playback state.
type view struct {
	// albums are the library's albums, most recently added first.
	albums []library.Album
	// albumList is the cursor and scroll position of the Albums tab.
	albumList list
	// tab is the open tab of the compact layout.
	tab tab
	// cursor is the highlighted row of the up next list in the mini layout.
	cursor int
}
