// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import "github.com/nicholas-fedor/gofi/internal/sources"

// view is the TUI state that is not playback state.
type view struct {
	// albums holds the albums of the active source that have loaded, most recently added first,
	// or the albums of one artist while the artist filter is set.
	albums *window[sources.Album]
	// search is the state of the Search view. It keeps its query and results while an artist
	// opened from them shows, so esc can go back to them.
	search *searchState
	// artist is the artist the Albums tab lists the albums of, or the zero filter for every album
	// of the active source.
	artist artistFilter
	// source is the display name of the active source, such as "Local".
	source string
	// lineup lists every source as the sidebar shows it, in display order, with its status and
	// album count. The model lists them again after every message.
	lineup []menuEntry
	// menu is the source menu of the Albums tab.
	menu sourceMenu
	// albumList is the cursor and scroll position of the Albums tab.
	albumList list
	// tab is the open view of the compact and full layouts. While the Search view shows, it is
	// the view the Search view goes back to.
	tab tab
	// active is the position of the active source in lineup.
	active int
	// cursor is the highlighted row of the up next list in the mini layout.
	cursor int
	// searching reports whether the Search view shows in place of the open tab.
	searching bool
	// typing reports whether the search input has focus, rather than the results.
	typing bool
}
