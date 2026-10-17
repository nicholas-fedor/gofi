// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// pageMsg delivers one page of a source's tracks, or why it could not be loaded.
type pageMsg struct {
	// err is why the page could not be loaded, or nil.
	err error
	// key is the key of the source the page was asked of.
	key string
	// page is the page the source returned.
	page sources.Page[sources.Track]
	// index is the index of the page in the listing.
	index int
	// gen is the generation of the source set the page was asked for in.
	gen uint64
}

// Update handles the messages of the Tracks view: the pages of tracks, which arrive whether the
// view shows or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
//   - bool: whether the message was the Tracks view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	page, ok := msg.(pageMsg)
	if !ok {
		return nil, false
	}

	return s.land(&page), true
}

// land takes in a page of tracks and asks for the pages still missing. A stale page is dropped.
// The outcome of a page that counts sets the source's status, and once the total of every track
// the source lists is known, it is the source's track count, which the favorites alone never
// are. A source that turns out to list no tracks, such as a plain Subsonic server answering
// [errors.ErrUnsupported], shows the note that says so rather than a failure. Any other failure
// shows where it happened, and is logged unless the request was canceled.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) land(msg *pageMsg) tea.Cmd {
	if s.stale(msg) {
		return nil
	}

	s.deps.Lineup.Report(msg.gen, msg.key, msg.err)

	switch {
	case errors.Is(msg.err, errors.ErrUnsupported):
		s.lister = nil
		s.tracks.Reset()
		s.follow()

		return nil
	case msg.err != nil:
		if !errors.Is(msg.err, context.Canceled) {
			s.deps.Log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load tracks")
		}

		s.tracks.Fail(msg.index, msg.err)

		return nil
	default:
		s.tracks.Store(msg.index, msg.page)
		s.follow()

		if total, more := s.tracks.Length(); !more && !s.favorites {
			s.deps.Lineup.Tallied(msg.key, total)
		}

		return s.load()
	}
}
