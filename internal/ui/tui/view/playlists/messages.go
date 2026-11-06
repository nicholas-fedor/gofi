// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// pageMsg delivers one page of a source's playlists, one row per playlist, or why it could not
// be loaded.
type pageMsg struct {
	list.PageMsg[media.Album]
}

// tracksMsg delivers the tracks of the playlist the detail asked for, or why they could not be
// loaded.
type tracksMsg struct {
	// err is why the tracks could not be loaded, or nil.
	err error
	// key is the key of the playlist's source, for the source's status.
	key string
	// ref is the Ref of the playlist.
	ref string
	// tracks are the playlist's tracks.
	tracks []media.Track
	// entries are the entries of one of gofi's own playlists, one per track, or nil.
	entries []playlists.Entry
	// favorites are the favorites of the Favorites detail, one per track, or nil.
	favorites []favorites.Favorite
	// plays are the plays of the Recently played detail, one per track, or none.
	plays library.Plays
	// gen is the generation the tracks were asked for in.
	gen uint64
}

// editedMsg reports how a change the view made to gofi's own playlists went, which the view
// reports and follows by listing them again.
type editedMsg struct {
	// err is why the playlists did not change, or nil.
	err error
}

// editFailedTitle is the title of the toast of a change to gofi's own playlists that failed.
const editFailedTitle = "Could not change playlist"

// Update handles the messages of the Playlists view: the pages of playlists, the tracks of the
// open detail, and how a change to gofi's own playlists went, which arrive whether the view shows
// or not. A change that failed asks the TUI for a toast that points at the log. Either way the
// view lists gofi's own playlists again, as it does after the playlists, the favorites or the plays
// changed. A tab's key closes the playlist detail.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
//   - bool: whether the message was the Playlists view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pageMsg:
		return s.landPage(&msg), true
	case tracksMsg:
		s.landDetail(&msg)

		return nil, true
	case editedMsg:
		return s.landEdited(&msg), true
	case view.ChangedMsg:
		return s.relist(msg.Kind)
	case view.TabKeyMsg:
		s.Close()

		return nil, true
	default:
		return nil, false
	}
}

// relist lists gofi's own playlists again after the playlists, the favorites or the plays changed,
// as [State.Changed] does.
//
// Parameters:
//   - kind: the library that changed.
//
// Returns:
//   - tea.Cmd: the commands that list them again, or nil.
//   - bool: whether the change was one the view follows.
func (s *State) relist(kind changes.Kind) (tea.Cmd, bool) {
	switch kind {
	case changes.KindPlaylists, changes.KindFavorites, changes.KindHistory:
		return s.Changed(), true
	default:
		return nil, false
	}
}

// landEdited lists gofi's own playlists again after a change, and asks the TUI for a toast that
// points at the log when the change failed.
//
// Parameters:
//   - msg: how the change went.
//
// Returns:
//   - tea.Cmd: the commands that list the playlists again, with the toast's ask after a failure.
func (s *State) landEdited(msg *editedMsg) tea.Cmd {
	if msg.err == nil {
		return s.Changed()
	}

	failed := view.ToastMsg{Err: msg.err, Title: editFailedTitle, Body: toast.LogBody, Kind: toast.Error}

	return tea.Batch(func() tea.Msg { return failed }, s.Changed())
}
