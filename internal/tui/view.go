// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback/warm"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/marks"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/cover"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// view is the TUI state that is not playback state.
type view struct {
	// dialogs holds the dialog open over the screen, such as Add Navidrome / Subsonic, and the
	// first run's Welcome dialog beneath the others.
	dialogs *dialog.Host
	// tabs are the tabs of the strip and the sidebar with their views, and the open tab.
	tabs *tabs.Tabs
	// cover holds what shows in the open tab's place: the Search, the Now playing and the
	// Settings views.
	cover *cover.Cover
	// lists is the Playlists view: its source, its listing and its playlist detail.
	lists *playlistsview.State
	// now reads the clock, which the Albums table's added times count from.
	now func() time.Time
	// queue is the cursor and scroll position of the Queue view.
	queue *queue.State
	// radio is the state of the Radio view: its stations, cursor and stream title age, and its
	// Browse.
	radio *radio.State
	// sources is the state of the Sources view: its cards, cursor, details, remove dialog and add
	// source menu.
	sources *sourcesview.State
	// albums is the state of the Albums view: its listing, its cover grid, its order and its
	// artist filter.
	albums *albumsview.State
	// artists is the state of the Artists view: its three columns, their cursors and the column
	// in focus.
	artists *artists.State
	// tracks is the state of the Tracks view: the tracks of the active source, the cursor and the
	// scroll position.
	tracks *tracks.State
	// artwork holds the album covers the art tiles draw, or nil to draw only placeholders.
	artwork *artwork.Artwork
	// upNext is the Up next panel's scroll and cursor and the Mini player queue's cursor, with
	// their keys.
	upNext *upnext.Panel
	// warm readies the item under the cursor, and an open playlist's first entry, to start
	// sooner.
	warm *warm.Warms
	// toasts is the stack of notifications drawn over the main panel.
	toasts toast.Stack
	// lineup lists every source as the sidebar shows it, in display order, with its status and
	// its count of the kind the open view counts. The model lists them again after every message.
	lineup []sourcelist.Choice
	// kinds declares the label of each kind of source, which names a source the sidebar does not
	// list, such as one removed while its tracks stay queued. It is nil to declare none.
	kinds accounts.Declarer
	// scrobble holds the scrobbler's latest report and the services whose queued plays a toast
	// reported.
	scrobble scrobble.Reports
	// addTo is the Add to playlist menu, which hangs under the row under the cursor.
	addTo *addto.Menu
	// marks is which of the rows the views show are favorites, and whether the current item is.
	marks marks.Marks
	// active is the position in lineup of the source the sidebar marks. That is the active source, or
	// the Playlists view's source while that view shows. It is -1 for gofi's own playlists, which the
	// sidebar does not list.
	active int
	// focus is the panel of the full layout that has focus.
	focus panelFocus
	// sidebar is the sidebar's cursor, which shows while the sidebar has focus.
	sidebar sidebar.Cursor
	// help is the state of the help overlay, which shows over the compact and full layouts.
	help help.State
}

// newView returns the TUI state a model starts with.
//
// The sort menu is closed and the main panel has focus. newView leaves nil the views that drive
// the model, such as the Albums, Queue, Artists and Playlists views, with the tabs and the cover
// that hold them and the Up next state. It leaves the album covers nil too, since they log through
// the model. The model makes them as it is built. The Add to playlist menu edits no playlists.
//
// Parameters:
//   - kinds: declares the label of each kind of source, or nil to declare none.
//
// Returns:
//   - view: the state.
func newView(kinds accounts.Declarer) view {
	return view{
		lists:    nil,
		now:      time.Now,
		queue:    nil,
		radio:    nil,
		sources:  nil,
		dialogs:  nil,
		tabs:     nil,
		cover:    nil,
		toasts:   toast.Stack{},
		marks:    marks.New(),
		scrobble: scrobble.NewReports(),
		artwork:  nil,
		albums:   nil,
		artists:  nil,
		tracks:   nil,
		help:     help.State{Open: false},
		warm:     nil,
		lineup:   nil,
		kinds:    kinds,
		addTo: addto.New(addto.Deps{
			Library: nil, Run: nil, Sources: nil, Toasts: nil, Log: nil, Changed: nil, Covered: nil,
		}),
		active:  0,
		upNext:  nil,
		focus:   focusMain,
		sidebar: sidebar.Cursor{},
	}
}
