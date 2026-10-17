// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/help"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radiobrowse"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// shelf is the state of one listing of album rows and the detail that opens from it: the Albums
// tab's albums, or the Playlists view's playlists, which its rows hold as albums.
type shelf struct {
	// albums holds the rows that have loaded: the albums of the active source, most recently added
	// first, or the albums of one artist while the artist filter is set, or the playlists of the
	// Playlists view's source.
	albums *paging.Window[sources.Album]
	// detail is the album or playlist detail shown in place of the list, or nil while the list
	// shows.
	detail *albumDetailState
	// source is the display name of the source the rows come from, such as "Local".
	source string
	// held is the Ref of the album the cursor goes back to once its row loads, after a scan
	// listed the local files again, or "" when the cursor stays where it is.
	held string
	// grid is the cover grid, which shows in place of the list while it is on.
	grid albumGrid
	// albumList is the cursor and scroll position of the list.
	albumList paging.Position
	// playlists reports whether the rows are playlists, as the Playlists view's are.
	playlists bool
	// creates reports whether the list ends with a row that creates a playlist, as the list of
	// gofi's own playlists does once it has loaded.
	creates bool
}

// view is the TUI state that is not playback state.
type view struct {
	// dialog is the flow dialog open over the screen, such as Add Navidrome / Subsonic, or nil.
	dialog dialog.Dialog
	// lists is the state of the Playlists view: its source, its listing and its playlist detail.
	lists *playlistsState
	// now reads the clock, which the Albums table's added times count from.
	now func() time.Time
	// search is the state of the Search view. It keeps its query and results while an artist
	// opened from them shows, so esc can go back to them.
	search *searchState
	// queue is the cursor and scroll position of the Queue view.
	queue *queue.State
	// radio is the state of the Radio view: its stations, cursor and stream title age.
	radio *radio.State
	// browse is the Radio view's Browse, which shows in the Radio panel's place while it is open,
	// or nil for a model without a directory.
	browse *radiobrowse.State
	// sources is the state of the Sources view: its cards, cursor, details, remove dialog and add
	// source menu.
	sources *sourcesview.State
	// settings is the Settings view, which shows in place of the open tab, or nil while it is
	// closed.
	settings *settingsview.State
	// welcome is the Welcome dialog of the first run, which shows in place of the open tab, or
	// nil once it closed.
	welcome *welcomedialog.Dialog
	// artists is the state of the Artists view: its three columns, their cursors and the column
	// in focus.
	artists *artists.State
	// tracks is the state of the Tracks view: the tracks of the active source, the cursor and the
	// scroll position.
	tracks *tracks.State
	// artwork holds the album covers the art tiles draw, or nil to draw only placeholders.
	artwork *artwork.Artwork
	// nextList is the cursor of the Up next panel while it has focus.
	nextList *queue.State
	// artist is the artist the Albums tab lists the albums of, or the zero filter for every album
	// of the active source.
	artist artistFilter
	// warm readies the item under the cursor, and an open playlist's first entry, to start
	// sooner.
	warm warmState
	// toasts is the stack of notifications drawn over the main panel.
	toasts toast.Stack
	// lineup lists every source as the sidebar shows it, in display order, with its status and
	// its count of the kind the open view counts. The model lists them again after every message.
	lineup []menuEntry
	// scrobble holds the scrobbler's latest report and the services whose queued plays a toast
	// reported.
	scrobble scrobbleState
	// nowPlaying is the Now playing view, which shows the current track in place of the open tab
	// while it is open, and the audio output it names.
	nowPlaying nowplaying.State
	// addTo is the Add to playlist menu, which hangs under the row under the cursor.
	addTo addToMenu
	// marks is which of the rows the views show are favorites, and whether the current item is.
	marks favoriteMarks
	// menu is the source menu, which opens over the Albums, Artists, Tracks and Playlists panels.
	menu sourceMenu
	// sort is the order of the Albums tab's listing, and the sort menu that opens over its panel.
	sort sortMenu
	// shelf is the Albums tab's listing and its album detail.
	shelf shelf
	// upNext is how far the wheel has scrolled the Up next panel of wide windows.
	upNext player.UpNextScroll
	// tab is the open view of the compact and full layouts. While the Search, Now playing or
	// Settings view shows in its place, it is the view that view goes back to.
	tab tab
	// active is the position in lineup of the source the sidebar marks: the active source, or the
	// Playlists view's source while that view shows, or -1 for gofi's own playlists, which the
	// sidebar does not list.
	active int
	// cursor is the highlighted row of the up next list in the mini layout.
	cursor int
	// focus is the panel of the full layout that has focus.
	focus panelFocus
	// sidebar is the position of the sidebar's cursor among the rows it stops on, while the
	// sidebar has focus.
	sidebar int
	// help is the state of the help overlay, which shows over the compact and full layouts.
	help help.State
	// searching reports whether the Search view shows in place of the open tab.
	searching bool
	// typing reports whether the search input has focus, rather than the results.
	typing bool
	// refused reports whether a flow dialog was refused since the last update, which a toast
	// says.
	refused bool
}

// newView returns the TUI state a model starts with: the Albums tab open with no view in its
// place, the search empty, the session's sort orders at their defaults, and the Up next panel
// following the current entry, and the main panel in focus. The views that drive the model, such
// as the Queue and Artists views and the Up next panel's cursor, and the album covers, which log
// through the model, are left nil for [NewModel] to make.
//
// Parameters:
//   - ctx: the root context, which the search works under.
//   - opts: the audio output the Now playing view names.
//   - lineup: the sources, which the search asks.
//
// Returns:
//   - view: the state.
func newView(ctx context.Context, opts *Options, lineup *sourceSet) view {
	return view{
		shelf: shelf{
			albums: paging.NewWindow[sources.Album](paging.DefaultPageSize), detail: nil, source: "", held: "",
			grid:      albumGrid{fetch: nil, size: gridSize{cols: 0, rows: 0}, top: 0, on: false},
			albumList: paging.Position{Cursor: 0, Offset: 0}, playlists: false, creates: false,
		},
		lists:      newPlaylistsState(ctx),
		now:        time.Now,
		search:     newSearchState(ctx, lineup.participants()),
		queue:      nil,
		radio:      nil,
		browse:     nil,
		sources:    nil,
		settings:   nil,
		welcome:    nil,
		dialog:     nil,
		toasts:     toast.Stack{},
		marks:      favoriteMarks{known: nil, asked: nil, playing: playingMark{}, gen: 0},
		scrobble:   newScrobbleState(),
		artwork:    nil,
		nowPlaying: nowplaying.State{Output: opts.Output, Open: false},
		artists:    nil,
		tracks:     nil,
		help:       help.State{Open: false},
		warm:       newWarmState(),
		artist:     artistFilter{ref: "", name: ""},
		lineup:     nil,
		menu:       sourceMenu{entries: nil, cursor: 0, open: false},
		sort:       newSortMenu(),
		addTo: addToMenu{
			request: addRequest{load: nil, title: "", artist: "", album: false}, names: nil, cursor: 0, open: false,
		},
		tab:       tabAlbums,
		active:    0,
		cursor:    0,
		upNext:    player.UpNextScroll{},
		nextList:  nil,
		focus:     focusMain,
		sidebar:   0,
		searching: false,
		typing:    false,
		refused:   false,
	}
}
