// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// pageMsg delivers one page of a source's albums, or why it could not be loaded.
type pageMsg struct {
	list.PageMsg[media.Album]
}

// Update handles the messages of the Albums view: the pages of albums and the album detail's
// tracks, which arrive whether the view shows or not. It also takes the TUI's hand-off of an
// album to open, once the album's source is the active one: the view lists every album of the
// source with the album's detail open over them.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
//   - bool: whether the message was the Albums view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case pageMsg:
		return s.land(&msg), true
	case detailTracksMsg:
		s.landDetail(&msg)

		return nil, true
	case view.OpenAlbumMsg:
		s.Filter(Artist{Ref: "", Name: ""})
		s.Show()

		return tea.Batch(s.OpenDetail(&msg.Album), s.Load()), true
	default:
		return nil, false
	}
}

// land takes in a page of albums and asks for the pages still missing. A page asked for in an
// older generation or of another source is stale and dropped. The outcome of a page that counts
// sets the source's status. Once the total of the full listing is known, it sets the source's
// count too. After a scan listed the local files again, the cursor goes back to its album once
// the album's row lands. The total of one artist's albums does not count the source. Nor does
// the total of a random listing, which counts one sample, or the total of the favorites alone.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) land(msg *pageMsg) tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if _, gen := s.rt.Lineup.Generation(); !ok || msg.Key != src.Key || !s.albums.Land(&msg.PageMsg, gen) {
		return nil
	}

	s.rt.Lineup.Report(msg.Gen, msg.Key, msg.Err)

	if msg.Err != nil {
		s.held = ""

		return nil
	}

	total, more := s.albums.Length()
	counts := s.artist.Ref == "" && s.order.inUse(s.artist) != media.SortRandom && !s.listsFavorites()

	if !more && counts {
		s.rt.Lineup.Tallied(msg.Key, total)
	}

	s.keep()

	cmd := s.Load()

	// Once every page around the cursor has landed without the album, it is not near enough to
	// find. The cursor stays where it is.
	if s.albums.Idle() {
		s.held = ""
	}

	return cmd
}
