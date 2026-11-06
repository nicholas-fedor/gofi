// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/help"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radiobrowse"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// view is the TUI state that is not playback state.
type view struct {
	// dialog is the flow dialog open over the screen, such as Add Navidrome / Subsonic, or nil.
	dialog dialog.Dialog
	// lists is the Playlists view: its source, its listing and its playlist detail.
	lists *playlistsview.State
	// now reads the clock, which the Albums table's added times count from.
	now func() time.Time
	// search is the state of the Search view. It keeps its query and results while an artist
	// opened from them shows, so esc can go back to them.
	search *searchview.State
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
	// albums is the state of the Albums view: its listing, its cover grid, its order and its
	// artist filter.
	albums *albumsview.State
	// artists is the state of the Artists view: its three columns, their cursors and the column
	// in focus.
	artists *artists.State
	// tracks is the state of the Tracks view: the tracks of the active source, the cursor and the
	// scroll position.
	tracks *tracks.State
	// detail is the album detail, which shows in place of the Albums tab's list while it is open,
	// or nil while the list shows.
	detail *albumdetail.State
	// artwork holds the album covers the art tiles draw, or nil to draw only placeholders.
	artwork *artwork.Artwork
	// nextList is the cursor of the Up next panel while it has focus.
	nextList *queue.State
	// warm readies the item under the cursor, and an open playlist's first entry, to start
	// sooner.
	warm warmState
	// toasts is the stack of notifications drawn over the main panel.
	toasts toast.Stack
	// lineup lists every source as the sidebar shows it, in display order, with its status and
	// its count of the kind the open view counts. The model lists them again after every message.
	lineup []tuiview.Choice
	// tabs are the tabs of the strip and the sidebar, with how each opens, keys and draws, built
	// once.
	tabs []tabSpec
	// scrobble holds the scrobbler's latest report and the services whose queued plays a toast
	// reported.
	scrobble scrobbleState
	// nowPlaying is the Now playing view, which shows the current track in place of the open tab
	// while it is open, and the audio output it names.
	nowPlaying nowplaying.State
	// addTo is the Add to playlist menu, which hangs under the row under the cursor.
	addTo playlistsview.AddTo
	// marks is which of the rows the views show are favorites, and whether the current item is.
	marks marks.Marks
	// menu is the source menu, which opens over the Albums, Artists, Tracks and Playlists panels.
	menu sourceMenu
	// sort is the sort menu that opens over the Albums and Tracks panels.
	sort sortMenu
	// upNext is how far the wheel has scrolled the Up next panel of wide windows.
	upNext player.UpNextScroll
	// tab is the open view of the compact and full layouts. While the Search, Now playing or
	// Settings view shows in its place, it is the view that view goes back to.
	tab tab
	// active is the position in lineup of the source the sidebar marks. That is the active source, or
	// the Playlists view's source while that view shows. It is -1 for gofi's own playlists, which the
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
	// refused reports whether a flow dialog was refused since the last update, which a toast
	// says.
	refused bool
}

// newView returns the TUI state a model starts with. The Albums tab is open with no view in its
// place, and the sort menu is closed. The Up next panel follows the current entry, and the main
// panel has focus. newView leaves nil the views that drive the model, such as the Albums, Search,
// Queue, Artists and Playlists views and the Up next panel's cursor. It leaves the album covers nil
// too, since they log through the model. The model makes them as it is built. The Add to playlist
// menu edits no playlists. The Now playing view names no audio output until a snapshot names one.
//
// Returns:
//   - view: the state.
func newView() view {
	return view{
		lists:      nil,
		now:        time.Now,
		search:     nil,
		queue:      nil,
		radio:      nil,
		browse:     nil,
		sources:    nil,
		settings:   nil,
		welcome:    nil,
		dialog:     nil,
		toasts:     toast.Stack{},
		marks:      marks.New(),
		scrobble:   newScrobbleState(),
		artwork:    nil,
		nowPlaying: nowplaying.State{},
		albums:     nil,
		artists:    nil,
		tracks:     nil,
		detail:     nil,
		help:       help.State{Open: false},
		warm:       newWarmState(),
		lineup:     nil,
		menu:       sourceMenu{entries: nil, cursor: 0, open: false},
		sort:       newSortMenu(),
		addTo:      playlistsview.NewAddTo(nil, nil),
		tab:        tabAlbums,
		tabs:       tabSpecs(),
		active:     0,
		cursor:     0,
		upNext:     player.UpNextScroll{},
		nextList:   nil,
		focus:      focusMain,
		sidebar:    0,
		refused:    false,
	}
}
