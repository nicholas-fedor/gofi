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
	// queue is the cursor and scroll position of the Queue view.
	queue *queueState
	// radio is the state of the Radio view: its stations, cursor and stream title age.
	radio *radioState
	// sources is the state of the Sources view: its cards, cursor, details and remove dialog.
	sources *sourcesState
	// detail is the album detail the Albums tab shows in place of the album list, or nil while the
	// list shows.
	detail *albumDetailState
	// artists is the state of the Artists view: its three columns, their cursors and the column
	// in focus.
	artists *artistsState
	// tracks is the state of the Tracks view: the tracks of the active source, the cursor and the
	// scroll position.
	tracks *trackState
	// grid is the cover grid of the Albums tab, which shows in place of the album list while it
	// is on.
	grid albumGrid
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
	// help is the state of the help overlay, which shows over the compact and full layouts.
	help helpState
	// searching reports whether the Search view shows in place of the open tab.
	searching bool
	// typing reports whether the search input has focus, rather than the results.
	typing bool
}
