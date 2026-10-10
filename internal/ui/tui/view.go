// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// view is the TUI state that is not playback state.
type view struct {
	// dialog is the flow dialog open over the screen, such as Add Navidrome / Subsonic, or nil.
	dialog flowDialog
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
	// artists is the state of the Artists view: its three columns, their cursors and the column
	// in focus.
	artists *artistsState
	// tracks is the state of the Tracks view: the tracks of the active source, the cursor and the
	// scroll position.
	tracks *trackState
	// artwork holds the album covers the art tiles draw, or nil to draw only placeholders.
	artwork *artwork
	// nextList is the cursor of the Up next panel while it has focus.
	nextList *queueState
	// artist is the artist the Albums tab lists the albums of, or the zero filter for every album
	// of the active source.
	artist artistFilter
	// source is the display name of the active source, such as "Local".
	source string
	// held is the Ref of the album the cursor goes back to once its row loads, after a scan
	// listed the local files again, or "" when the cursor stays where it is.
	held string
	// toasts is the stack of notifications drawn over the main panel.
	toasts toastState
	// lineup lists every source as the sidebar shows it, in display order, with its status and
	// album count. The model lists them again after every message.
	lineup []menuEntry
	// scrobble holds the scrobbler's latest report and the services whose queued plays a toast
	// reported.
	scrobble scrobbleState
	// nowPlaying is the Now playing view, which shows the current track in place of the open tab
	// while it is open, and the audio output it names.
	nowPlaying nowPlayingView
	// grid is the cover grid of the Albums tab, which shows in place of the album list while it
	// is on.
	grid albumGrid
	// menu is the source menu, which opens over the Albums, Artists and Tracks panels.
	menu sourceMenu
	// sort is the order of the Albums tab's listing, and the sort menu that opens over its panel.
	sort sortMenu
	// adding is the add source menu, which opens over the Sources panel.
	adding addMenu
	// albumList is the cursor and scroll position of the Albums tab.
	albumList list
	// upNext is how far the wheel has scrolled the Up next panel of wide windows.
	upNext upNextScroll
	// tab is the open view of the compact and full layouts. While the Search, Now playing or
	// Settings view shows in its place, it is the view that view goes back to.
	tab tab
	// active is the position of the active source in lineup.
	active int
	// cursor is the highlighted row of the up next list in the mini layout.
	cursor int
	// focus is the panel of the full layout that has focus.
	focus panelFocus
	// sidebar is the position of the sidebar's cursor among the rows it stops on, while the
	// sidebar has focus.
	sidebar int
	// help is the state of the help overlay, which shows over the compact and full layouts.
	help helpState
	// searching reports whether the Search view shows in place of the open tab.
	searching bool
	// typing reports whether the search input has focus, rather than the results.
	typing bool
	// playlists reports whether the Albums tab lists the active source's playlists in place of
	// its albums, which albums holds as rows, as a source that lists playlists and no albums,
	// such as YouTube, does.
	playlists bool
}

// newView returns the TUI state a model starts with: the Albums tab open with no view in its
// place, the search empty, the session's sort orders at their defaults, and the Up next panel
// following the current entry, and the main panel in focus. The views that drive the model, such
// as the Queue and Artists views and the Up next panel's cursor, are left nil for [NewModel] to
// make.
//
// Parameters:
//   - ctx: the root context, which the search and the album covers work under.
//   - opts: the covers to draw and the audio output the Now playing view names.
//   - lineup: the sources, which the search asks.
//
// Returns:
//   - view: the state.
func newView(ctx context.Context, opts *Options, lineup *sourceSet) view {
	return view{
		albums:     newWindow[sources.Album](defaultPageSize),
		now:        time.Now,
		search:     newSearchState(ctx, lineup.participants()),
		queue:      nil,
		radio:      nil,
		sources:    nil,
		detail:     nil,
		settings:   nil,
		welcome:    nil,
		dialog:     nil,
		toasts:     toastState{shown: nil},
		scrobble:   newScrobbleState(),
		artwork:    newArtwork(ctx, opts.Covers),
		nowPlaying: nowPlayingView{output: opts.Output, open: false},
		artists:    nil,
		tracks:     nil,
		grid:       albumGrid{fetch: nil, size: gridSize{cols: 0, rows: 0}, top: 0, on: false},
		help:       helpState{open: false},
		artist:     artistFilter{ref: "", name: ""},
		source:     "",
		held:       "",
		lineup:     nil,
		menu:       sourceMenu{entries: nil, cursor: 0, open: false},
		sort:       newSortMenu(),
		adding:     addMenu{cursor: 0, open: false},
		albumList:  list{cursor: 0, offset: 0},
		tab:        tabAlbums,
		active:     0,
		cursor:     0,
		upNext:     upNextScroll{anchor: 0, shift: 0},
		nextList:   nil,
		focus:      focusMain,
		sidebar:    0,
		searching:  false,
		typing:     false,
		playlists:  false,
	}
}
