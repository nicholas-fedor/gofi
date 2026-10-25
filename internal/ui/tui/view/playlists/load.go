// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Changed lists gofi's own playlists again after a command or the TUI changed them, or the
// favorites or the plays changed, while the view lists them: the listing keeps its cursor, and an
// open detail keeps its rows and its cursor while it loads them again, or closes once its
// playlist is gone.
//
// Returns:
//   - tea.Cmd: the commands for the listing's pages and the detail's entries, or nil while the
//     view lists another source.
func (s *State) Changed() tea.Cmd {
	if s.key != sources.PlaylistsKey {
		return nil
	}

	pos, detail := s.list, s.detail
	src, _ := s.sourceOf(sources.PlaylistsKey)

	s.show(&src)

	s.list, s.detail = pos, detail

	return tea.Batch(s.Load(), s.refreshDetail())
}

// Choose makes the view list the source with key from its first playlist.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when the source is the one the
//     view lists already or no source the view lists has key.
func (s *State) Choose(key string) tea.Cmd {
	src, ok := s.sourceOf(key)
	if !ok || key == s.key {
		return nil
	}

	s.show(&src)

	return s.Load()
}

// Load asks the view's source for the pages of playlists missing around the cursor, or around the
// cards while the grid shows, under the view's generation. The source is looked up as the
// sources read now give it, so a source removed since asks nothing.
//
// Returns:
//   - tea.Cmd: one command per missing page, or nil when none is missing.
func (s *State) Load() tea.Cmd {
	if _, ok := s.sourceOf(s.key); !ok {
		return nil
	}

	visible := s.rows
	if s.grid.On() {
		visible = s.grid.Visible()
	}

	return s.fetch(s.playlists.Missing(s.list.Cursor, visible))
}

// Open readies the view as it opens. The first time it opens, and when the source it listed is
// gone, it lists the first source of its source menu, gofi's own playlists when gofi keeps them.
// Otherwise it keeps its listing and asks for the pages still missing.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Open() tea.Cmd {
	if _, ok := s.sourceOf(s.key); !ok {
		listed := s.deps.Sources()
		if len(listed) == 0 {
			return nil
		}

		s.show(&listed[0])
	}

	return s.Load()
}

// Refresh drops what the view's source keeps and lists it again from its first playlist, as
// ctrl+r does for the active source. An open playlist detail loads its tracks again.
//
// Returns:
//   - tea.Cmd: the commands for the first pages and the playlist's tracks, or nil when the view
//     lists no source.
func (s *State) Refresh() tea.Cmd {
	src, ok := s.sourceOf(s.key)
	if !ok {
		return nil
	}

	s.deps.Lineup.Refresh(src.Key)

	detail := s.detail

	s.show(&src)

	s.detail = detail

	return tea.Batch(s.Load(), s.reloadDetail())
}

// Resize fits the view to the window: the grid to the main panel, the list keeps its cursor in
// sight, the detail fits the panel, and the pages the taller panel shows load, once the view
// lists a source.
//
// Parameters:
//   - rows: how many rows the list shows.
//   - width: the width of the main panel, including its border.
//   - height: the height of the main panel, including its border.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Resize(rows, width, height int) tea.Cmd {
	s.rows, s.height = rows, height
	s.grid.Fit(width, height)
	s.follow()

	if s.detail != nil {
		s.detail.list.Resize(height)
	}

	return s.Load()
}

// Step makes the view list the source before or after the one it lists, in the order of its
// source menu, wrapping around at either end.
//
// Parameters:
//   - by: 1 for the source after, or -1 for the one before.
//
// Returns:
//   - tea.Cmd: the commands for the source's first pages, or nil when the view lists one source
//     or none.
func (s *State) Step(by int) tea.Cmd {
	listed := s.deps.Sources()
	count := len(listed)

	if count <= 1 {
		return nil
	}

	at := max(slices.IndexFunc(listed, func(src Source) bool { return src.Key == s.key }), 0)

	return s.Choose(listed[(at+by+count)%count].Key)
}

// bound returns how many rows the list scrolls through, as [paging.Window.Bound] gives it, with
// the row that creates a playlist.
//
// Returns:
//   - int: the rows, or [math.MaxInt] for no bound.
func (s *State) bound() int {
	if _, more := s.playlists.Length(); s.creates && !more {
		return s.count()
	}

	return s.playlists.Bound()
}

// count returns how many rows the list holds as far as it knows: its playlists, and the row that
// creates a playlist once the list of gofi's own has loaded.
//
// Returns:
//   - int: the rows.
func (s *State) count() int {
	length, more := s.playlists.Length()
	if s.creates && !more {
		return length + 1
	}

	return length
}

// creating reports whether the cursor is on the row that creates a playlist.
//
// Returns:
//   - bool: whether it is.
func (s *State) creating() bool {
	length, more := s.playlists.Length()

	return s.creates && !more && s.list.Cursor == length
}

// fetch asks the view's source for pages of its playlists under the view's generation, which land
// as pages of albums.
//
// Parameters:
//   - pages: the indexes of the pages, which [paging.Window.Missing] has marked in flight.
//
// Returns:
//   - tea.Cmd: one command per page, or nil when the view lists no source or there is no page.
func (s *State) fetch(pages []int) tea.Cmd {
	src, ok := s.sourceOf(s.key)
	if !ok || src.Lists == nil {
		return nil
	}

	ctx, gen := s.generation()
	size := s.playlists.Size()

	cmds := make([]tea.Cmd, 0, len(pages))
	for _, index := range pages {
		query := media.ListQuery{Offset: index * size, Limit: size}

		cmds = append(cmds, askPlaylists(ctx, gen, src.Lists, src.Key, index, query))
	}

	return tea.Batch(cmds...)
}

// follow keeps the list's cursor within the rows known so far, the row that creates a playlist
// among them, and scrolls the list to show it.
func (s *State) follow() {
	length := s.count()
	pos := &s.list

	pos.Cursor = max(min(pos.Cursor, length-1), 0)
	pos.Offset = paging.Scrolled(pos.Offset, pos.Cursor, s.rows, s.bound())
}

// landPage takes in a page of the view's playlists and asks for the pages still missing. A page
// asked for in an older generation of the view, or of another source, is stale and dropped. The
// outcome sets the source's status, and once the total of the listing is known, the source's
// count of playlists. An open playlist detail takes its playlist's row as the page gives it.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) landPage(msg *pageMsg) tea.Cmd {
	if _, gen := s.generation(); msg.gen != gen || msg.key != s.key {
		return nil
	}

	s.noted(msg.key, msg.err)

	if msg.err != nil {
		s.deps.Log.Warn().Err(msg.err).Str("source", msg.key).Msg("could not load playlists")
		s.playlists.Fail(msg.index, msg.err)

		return nil
	}

	s.playlists.Store(msg.index, msg.page)
	s.keepRow()

	if total, more := s.playlists.Length(); !more {
		s.deps.Lineup.Tallied(msg.key, total)
	}

	s.follow()

	return s.Load()
}
