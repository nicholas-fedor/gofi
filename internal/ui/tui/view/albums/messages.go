// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// pageMsg delivers one page of a source's albums, or why it could not be loaded.
type pageMsg struct {
	// err is why the page could not be loaded, or nil.
	err error
	// key is the key of the source the page was asked of.
	key string
	// page is the page the source returned.
	page sources.Page[sources.Album]
	// index is the index of the page in the listing.
	index int
	// gen is the generation of the source set the page was asked for in.
	gen uint64
}

// OpenMsg asks the caller to open the album detail of an album of the active source.
type OpenMsg struct {
	// Album is the album.
	Album sources.Album
}

// Update handles the messages of the Albums view: the pages of albums, which arrive whether the
// view shows or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
//   - bool: whether the message was the Albums view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	page, ok := msg.(pageMsg)
	if !ok {
		return nil, false
	}

	return s.land(&page), true
}

// land takes in a page of albums and asks for the pages still missing. A page asked for in an
// older generation or of another source is stale and dropped. The outcome of a page that counts
// sets the source's status, and once the total of the full listing is known, the source's count.
// After a scan listed the local files again, the cursor goes back to its album once the album's
// row lands. The total of one artist's albums does not count the source, and neither does the
// total of a random listing, which counts one sample, or of the favorites alone.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) land(msg *pageMsg) tea.Cmd {
	src := s.deps.Active()
	if _, gen := s.deps.Lineup.Generation(); src == nil || msg.gen != gen || msg.key != src.Key {
		return nil
	}

	s.deps.Lineup.Report(msg.gen, msg.key, msg.err)

	if msg.err != nil {
		s.deps.Log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load albums")
		s.albums.Fail(msg.index, msg.err)

		s.held = ""

		return nil
	}

	s.albums.Store(msg.index, msg.page)

	total, more := s.albums.Length()
	counts := s.artist.Ref == "" && s.order.inUse(s.artist) != sources.SortRandom && !s.listsFavorites()

	if !more && counts {
		s.deps.Lineup.Tallied(msg.key, total)
	}

	s.keep()
	s.follow()

	cmd := s.Load()

	// Once every page around the cursor has landed without the album, it is not near enough to
	// find, and the cursor stays where it is.
	if s.albums.Idle() {
		s.held = ""
	}

	return cmd
}
