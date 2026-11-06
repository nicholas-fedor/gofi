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
// tracks, which arrive whether the view shows or not. It also takes what the TUI hands the views: a
// new listing of the active source, a tab's key, and an artist or an album to open.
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
	default:
		return s.follow(msg)
	}
}

// follow takes what the TUI hands the views, which the Albums view follows whether it shows or not:
//   - a new listing of the active source: another source drops the artist filter and the album
//     detail, a refresh lists from the top, a scan keeps the cursor on its album, and a dropped
//     filter lists every album again.
//   - a tab's key, which closes the album detail.
//   - an artist to open, once its source is the active one: the view lists the artist's albums.
//   - an album to open, once its source is the active one: the view lists every album of the
//     source with the album's detail open over them.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the detail's tracks, or nil.
//   - bool: whether the message was one the view follows.
func (s *State) follow(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case view.ListingMsg:
		s.startOver(msg.Why)

		return s.Load(), true
	case view.TabKeyMsg:
		s.CloseDetail()

		return nil, true
	case view.OpenArtistMsg:
		s.CloseDetail()
		s.Filter(Artist{Ref: msg.Artist.Ref, Name: msg.Artist.Name})
		s.Show()

		return s.Load(), true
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

// startOver readies the listing to start over, as the reason it does asks.
//
// Parameters:
//   - why: why the listing starts over.
func (s *State) startOver(why view.Relist) {
	switch why {
	case view.Switched:
		s.Filter(Artist{Ref: "", Name: ""})
		s.CloseDetail()
		s.Show()
	case view.Rescanned:
		s.rescan()
	case view.Unfiltered:
		s.Filter(Artist{Ref: "", Name: ""})
		s.Show()
	default:
		// A refresh lists the source from the top.
		s.Show()
	}
}
