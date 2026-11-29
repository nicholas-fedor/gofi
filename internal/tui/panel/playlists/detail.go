// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
)

// landDetail takes in the tracks the detail asked for.
//
// An answer for the open playlist and the view's generation sets the source's status. Its failure
// is logged, except for one of gofi's own playlists that a command deleted, whose detail closes.
// Other answers are stale and dropped.
//
// Parameters:
//   - msg: the tracks, or why they could not be loaded.
func (s *State) landDetail(msg *detail.TracksMsg) {
	if s.detail == nil || !s.detail.Land(msg) {
		return
	}

	if errors.Is(msg.Err, playlists.ErrNoPlaylist) {
		s.detail = nil

		return
	}

	s.noted(msg.Key, msg.Err)
}

// openDetail opens the detail of the playlist under the cursor and asks its source for the
// playlist's tracks, under the view's generation.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when the cursor is on no loaded playlist.
func (s *State) openDetail() tea.Cmd {
	playlist, ok := s.playlists.Focused()
	if !ok {
		return nil
	}

	s.detail = detail.New(&playlist, s.rt, &detail.Deps{
		Library: s.deps.Library, Stations: s.deps.Stations, SourceName: s.deps.SourceName, Kinds: s.deps.Kinds,
		AskDelete: s.askDelete, Edit: s.edit,
	})
	s.detail.Resize(s.height)

	return s.reloadDetail()
}

// refreshDetail asks again for the rows of the open detail of one of gofi's own lists, under the
// view's generation.
//
// It keeps the rows it shows until the answer lands, which keeps the cursor in range.
//
// Returns:
//   - tea.Cmd: the command, which delivers a [detail.TracksMsg], or nil while no such detail
//     shows.
func (s *State) refreshDetail() tea.Cmd {
	open := s.detail

	src, ok := s.sourceOf(s.key)
	if open == nil || !ok {
		return nil
	}

	ctx, gen := s.generation()

	return open.Refresh(ctx, gen, s.rows(&src))
}

// reloadDetail asks the view's source for the tracks of its open playlist detail, under the view's
// generation.
//
// The detail shows its loading row until they land.
//
// Returns:
//   - tea.Cmd: the command, which delivers a [detail.TracksMsg], or nil while no detail shows.
func (s *State) reloadDetail() tea.Cmd {
	open := s.detail

	src, ok := s.sourceOf(s.key)
	if open == nil || !ok {
		return nil
	}

	ctx, gen := s.generation()

	return open.Reload(ctx, gen, s.rows(&src))
}

// rows returns where a source keeps the rows of its playlist details: gofi's built-in lists and
// its own playlists for gofi's own lists, and the source's playlists.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - *detail.Rows: where the rows load from.
func (s *State) rows(src *listedSource) *detail.Rows {
	return &detail.Rows{Builtins: s.builtins(src), Own: s.own(src), Lists: src.Lists}
}
