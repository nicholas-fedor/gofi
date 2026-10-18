// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
)

// pageMsg delivers one page of a source's playlists, one row per playlist, or why it could not
// be loaded.
type pageMsg struct {
	// err is why the page could not be loaded, or nil.
	err error
	// key is the key of the source the page was asked of.
	key string
	// page is the page the source returned, its playlists as albums.
	page sources.Page[sources.Album]
	// index is the index of the page in the listing.
	index int
	// gen is the generation of the view the page was asked for in.
	gen uint64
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
	tracks []sources.Track
	// entries are the entries of one of gofi's own playlists, one per track, or nil.
	entries []playlists.Entry
	// favorites are the favorites of the Favorites detail, one per track, or nil.
	favorites []favorites.Favorite
	// plays are the plays of the Recently played detail, one per track, or none.
	plays gofi.Plays
	// gen is the generation the tracks were asked for in.
	gen uint64
}

// EditedMsg reports how a change the view made to gofi's own playlists went, which the caller
// reports and follows by listing them again.
type EditedMsg struct {
	// Err is why the playlists did not change, or nil.
	Err error
}

// Update handles the messages of the Playlists view: the pages of playlists and the tracks of
// the open detail, which arrive whether the view shows or not.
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
	default:
		return nil, false
	}
}
