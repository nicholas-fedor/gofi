// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// view is the TUI state that is not playback state.
type view struct {
	// dialogs holds the dialog open over the screen, such as Add Navidrome / Subsonic, and the
	// first run's Welcome dialog beneath the others.
	dialogs *dialog.Host
	// panel is the main panel: the tabs with their views, what shows in the open tab's place, and
	// the marks of the favorites the views show.
	panel *panel.Panel
	// now reads the clock, which the Albums table's added times count from.
	now func() time.Time
	// artwork holds the album covers the art tiles draw, or nil to draw only placeholders.
	artwork *artwork.Artwork
	// upNext is the Up next panel's scroll and cursor and the Mini player queue's cursor, with
	// their keys.
	upNext *upnext.Panel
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
// the model, such as the Albums, Queue, Artists and Playlists views, with the main panel that
// holds them and the Up next state. It leaves the album covers nil too, since they log through
// the model. The model makes them as it is built.
//
// Parameters:
//   - kinds: declares the label of each kind of source, or nil to declare none.
//
// Returns:
//   - view: the state.
func newView(kinds accounts.Declarer) view {
	return view{
		now:      time.Now,
		dialogs:  nil,
		panel:    nil,
		toasts:   toast.Stack{},
		scrobble: scrobble.NewReports(),
		artwork:  nil,
		help:     help.State{Open: false},
		lineup:   nil,
		kinds:    kinds,
		active:   0,
		upNext:   nil,
		focus:    focusMain,
		sidebar:  sidebar.Cursor{},
	}
}
