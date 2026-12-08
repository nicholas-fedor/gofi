// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
)

// BuiltinOpen returns the Ref of the built-in list whose detail the view shows.
//
// Returns:
//   - string: [library.FavoritesRef] or [library.RecentRef], or "" while no built-in list's detail
//     shows.
func (s *State) BuiltinOpen() string {
	playlist, ok := s.opened()
	if !ok || s.key != source.PlaylistsKey || !library.BuiltIn(playlist.Ref) {
		return ""
	}

	return playlist.Ref
}

// KeepsOwn reports whether the view lists gofi's own playlists among its sources.
//
// Returns:
//   - bool: whether it does.
func (s *State) KeepsOwn() bool {
	_, ok := s.sourceOf(source.PlaylistsKey)

	return ok
}

// OpenBuiltin lists gofi's own playlists and opens the detail of one of its built-in lists, as the
// sidebar's row for it does. While the listing loads, the detail opens once the list's row has
// loaded.
//
// Parameters:
//   - ref: [library.FavoritesRef] or [library.RecentRef].
//
// Returns:
//   - tea.Cmd: the commands for the listing's pages and the list's tracks, or nil while gofi keeps
//     no playlists.
func (s *State) OpenBuiltin(ref string) tea.Cmd {
	src, ok := s.sourceOf(source.PlaylistsKey)
	if !ok {
		return nil
	}

	s.pickers.Close()

	if s.key != source.PlaylistsKey {
		s.show(&src)
	}

	s.detail, s.opening = nil, ref

	return tea.Batch(s.openWaiting(), s.load())
}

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

// openDetail opens the detail of the playlist under the cursor and requests the playlist's tracks
// from its source, under the view's generation.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil when the cursor is on no loaded playlist.
func (s *State) openDetail() tea.Cmd {
	playlist, ok := s.playlists.Focused()
	if !ok {
		return nil
	}

	src, _ := s.sourceOf(playlist.Source)

	s.detail = detail.New(&playlist, s.rt, &detail.Deps{
		Library: s.deps.Library, Editor: src.Editor, Stations: s.deps.Stations, SourceName: s.deps.SourceName,
		Kinds: s.deps.Kinds, AskDelete: s.askDelete, Edit: s.edit,
	})
	s.detail.Resize(s.height)

	return s.askDetail((*detail.Detail).Reload)
}

// openWaiting opens the detail of the built-in list the view waits to open, once its row has
// loaded. The built-in lists come first, so a listing whose first page lacks the row has none, and
// the view stops waiting.
//
// Returns:
//   - tea.Cmd: the command that loads the list's tracks, or nil while it waits or waits for none.
func (s *State) openWaiting() tea.Cmd {
	if s.opening == "" {
		return nil
	}

	at, found := s.playlists.Find(func(row *catalog.Playlist) bool { return row.Ref == s.opening })
	if !found {
		if _, loaded := s.playlists.Row(0); loaded {
			s.opening = ""
		}

		return nil
	}

	s.opening = ""
	s.playlists.Point(at)

	return s.openDetail()
}

// askDetail asks the view's source for the tracks of its open playlist detail, under the view's
// generation.
//
// [detail.Detail.Reload] shows the detail's loading row until the tracks arrive.
// [detail.Detail.Refresh] keeps the rows it shows, which keeps the cursor in range, and asks only
// for a detail of one of gofi's own lists.
//
// Parameters:
//   - ask: the detail's ask, such as [detail.Detail.Reload], which reads where the source keeps
//     its rows.
//
// Returns:
//   - tea.Cmd: the command ask returns, or nil while no detail shows.
func (s *State) askDetail(ask func(*detail.Detail, context.Context, uint64, *detail.Rows) tea.Cmd) tea.Cmd {
	open := s.detail

	src, ok := s.sourceOf(s.key)
	if open == nil || !ok {
		return nil
	}

	ctx, gen := s.generation()

	return ask(open, ctx, gen, s.rows(&src))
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
