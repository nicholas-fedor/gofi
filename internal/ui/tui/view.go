// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// view is the TUI state that is not playback state.
type view struct {
	// albums holds the albums of the active source that have loaded, most recently added first,
	// or the albums of one artist while the artist filter is set.
	albums *window[sources.Album]
	// now reads the clock, which the Albums table's added times count from.
	now func() time.Time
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
	// settings is the Settings view, which shows in place of the open tab, or nil while it is
	// closed.
	settings *settingsState
	// welcome is the Welcome dialog of the first run, which shows in place of the open tab, or
	// nil once it closed.
	welcome *welcomeState
	// dialog is the flow dialog open over the screen, such as Add Navidrome / Subsonic, or nil.
	dialog flowDialog
	// artists is the state of the Artists view: its three columns, their cursors and the column
	// in focus.
	artists *artistsState
	// tracks is the state of the Tracks view: the tracks of the active source, the cursor and the
	// scroll position.
	tracks *trackState
	// artist is the artist the Albums tab lists the albums of, or the zero filter for every album
	// of the active source.
	artist artistFilter
	// source is the display name of the active source, such as "Local".
	source string
	// toasts is the stack of notifications drawn over the main panel.
	toasts toastState
	// artwork holds the album covers the art tiles draw, or nil to draw only placeholders.
	artwork *artwork
	// lineup lists every source as the sidebar shows it, in display order, with its status and
	// album count. The model lists them again after every message.
	lineup []menuEntry
	// grid is the cover grid of the Albums tab, which shows in place of the album list while it
	// is on.
	grid albumGrid
	// menu is the source menu, which opens over the Albums, Artists and Tracks panels.
	menu sourceMenu
	// sort is the order of the Albums tab's listing, and the sort menu that opens over its panel.
	sort sortMenu
	// albumList is the cursor and scroll position of the Albums tab.
	albumList list
	// tab is the open view of the compact and full layouts. While the Search, Now playing or
	// Settings view shows in its place, it is the view that view goes back to.
	tab tab
	// active is the position of the active source in lineup.
	active int
	// cursor is the highlighted row of the up next list in the mini layout.
	cursor int
	// nowPlaying is the Now playing view, which shows the current track in place of the open tab
	// while it is open.
	nowPlaying nowPlayingView
	// help is the state of the help overlay, which shows over the compact and full layouts.
	help helpState
	// searching reports whether the Search view shows in place of the open tab.
	searching bool
	// typing reports whether the search input has focus, rather than the results.
	typing bool
}
