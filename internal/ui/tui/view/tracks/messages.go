// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// pageMsg delivers one page of a source's tracks, or why it could not be loaded. It is the
// Tracks view's own message, so no other view takes it.
type pageMsg struct {
	list.PageMsg[media.Track]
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
// The outcome of a page that counts sets the source's status. Once the total of every track the
// source lists is known, it is the source's track count. The favorites alone never set the
// count. A source that turns out to list no tracks, such as a plain Subsonic server answering
// [errors.ErrUnsupported], shows the note that says so rather than a failure. Any other failure
// shows where it happened, and is logged unless the request was canceled.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) land(msg *pageMsg) tea.Cmd {
	ctx, gen := s.deps.Lineup.Generation()
	if !s.list.Land(&msg.PageMsg, gen) {
		return nil
	}

	s.deps.Lineup.Report(msg.Gen, msg.Key, msg.Err)

	switch {
	case errors.Is(msg.Err, errors.ErrUnsupported):
		s.list.Reset(msg.Key, msg.Gen, nil)

		return nil
	case msg.Err != nil:
		if !errors.Is(msg.Err, context.Canceled) {
			s.deps.Log.Warn().Err(msg.Err).Str("source", msg.Key).Msg("could not load tracks")
		}

		return nil
	default:
		if total, more := s.list.Length(); !more && !s.favorites {
			s.deps.Lineup.Tallied(msg.Key, total)
		}

		return s.list.Load(ctx, gen)
	}
}
