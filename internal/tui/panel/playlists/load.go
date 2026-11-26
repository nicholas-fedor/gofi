// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// pageMsg delivers one page of a source's playlists, one row per playlist, or why it could not
// be loaded.
type pageMsg struct {
	list.PageMsg[catalog.Album]
}

// editFailedTitle is the title of the toast of a change to gofi's own playlists that failed.
const editFailedTitle = "Could not change playlist"

// Changed lists gofi's own playlists again while the view lists them. It runs after a command or
// the TUI changed them, or after the favorites or the plays changed. The listing keeps its
// cursor. An open detail keeps its rows and its cursor while it loads them again, or closes once
// its playlist is gone.
//
// Returns:
//   - tea.Cmd: the commands for the listing's pages and the detail's entries, or nil while the
//     view lists another source.
func (s *State) Changed() tea.Cmd {
	if s.key != source.PlaylistsKey {
		return nil
	}

	src, _ := s.sourceOf(source.PlaylistsKey)

	// The listing starts again in a new generation with the cursor, the scroll position and the
	// open detail kept.
	s.name(&src)
	s.playlists.Clear()
	s.grid.Rewind()
	s.bump()
	s.playlists.Follow(src.Key, s.gen, playlistPager(src.Lists, s.orderOf(&src)))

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

	ctx, gen := s.generation()

	if s.grid.On() {
		return s.playlists.LoadAround(ctx, gen, s.grid.Visible())
	}

	return s.playlists.Load(ctx, gen)
}

// Open readies the view as it opens.
//
// The first time it opens, and when the source it listed is gone, it lists the first source of its
// source menu. That is gofi's own playlists when gofi keeps them. Otherwise it keeps its listing
// and asks for the pages still missing. It opens with the source and sort menus closed.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Open() tea.Cmd {
	s.pickers.Close()

	if _, ok := s.sourceOf(s.key); !ok {
		listed := s.sources()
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

	if src.Refresh != nil {
		src.Refresh()
	}

	open := s.detail

	s.show(&src)

	s.detail = open

	return tea.Batch(s.Load(), s.reloadDetail())
}

// Resize fits the view to the panel it draws in.
//
// The grid fits the panel, and the list keeps its cursor in sight. The detail fits the panel. Once
// the view lists a source, the pages the taller panel shows load. An empty panel closes the source
// or the sort menu.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - tea.Cmd: the commands for the missing pages, or nil.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	if area.Height == 0 {
		s.pickers.Close()
	}

	rows, width, height := max(area.Height-style.BorderCells-table.HeaderRows, 0), area.Width, area.Height

	s.height = height
	s.grid.Fit(width, height)
	s.playlists.Resize(rows)

	if s.detail != nil {
		s.detail.Resize(height)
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
	listed := s.sources()
	count := len(listed)

	if count <= 1 {
		return nil
	}

	at := max(slices.IndexFunc(listed, func(src Source) bool { return src.Key == s.key }), 0)

	return s.Choose(listed[(at+by+count)%count].Key)
}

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
	case detail.TracksMsg:
		s.landDetail(&msg)

		return nil, true
	case detail.EditedMsg:
		return s.landEdited(&msg), true
	case ask.ChangedMsg:
		return s.relist(msg.Kind)
	case view.TabKeyMsg:
		s.Close()

		return nil, true
	default:
		return nil, false
	}
}

// sources returns the sources the view lists, in the order of its source menu, as the lineup
// lists them now.
//
// Returns:
//   - []Source: the sources.
func (s *State) sources() []Source {
	listed := s.deps.Sources.PlaylistSources()
	offered := make([]Source, 0, len(listed))

	for i := range listed {
		src := &listed[i]

		count, counted := s.deps.Sources.PlaylistTotal(src.Key)

		offered = append(offered, Source{
			Lists: src.Lists, Warm: src.Warm, Refresh: src.Refresh, Sorts: src.PlaylistSorts, Key: src.Key,
			Name: src.Name, Count: count,
			Status: src.Status, Counted: counted,
		})
	}

	return offered
}

// creating reports whether the cursor is on the row that creates a playlist.
//
// Returns:
//   - bool: whether it is.
func (s *State) creating() bool {
	length, more := s.playlists.Length()

	return s.creates && !more && s.playlists.Cursor() == length
}

// landEdited lists gofi's own playlists again after a change, and asks the TUI for a toast that
// points at the log when the change failed.
//
// Parameters:
//   - msg: how the change went.
//
// Returns:
//   - tea.Cmd: the commands that list the playlists again, with the toast's ask after a failure.
func (s *State) landEdited(msg *detail.EditedMsg) tea.Cmd {
	if msg.Err == nil {
		return s.Changed()
	}

	failed := ask.ToastMsg{Err: msg.Err, Title: editFailedTitle, Body: ask.LogBody, Kind: ask.Error}

	return tea.Batch(func() tea.Msg { return failed }, s.Changed())
}

// landPage takes in a page of the view's playlists and asks for the pages still missing. A page
// asked for in an older generation of the view, or of another source, is stale and dropped. The
// outcome sets the source's status. Once the total of the listing is known, it also sets the
// source's count of playlists. An open playlist detail takes its playlist's row as the page gives
// it.
//
// Parameters:
//   - msg: the page, or why it could not be loaded.
//
// Returns:
//   - tea.Cmd: the commands for the pages still missing, or nil.
func (s *State) landPage(msg *pageMsg) tea.Cmd {
	if _, gen := s.generation(); !s.playlists.Land(&msg.PageMsg, gen) {
		return nil
	}

	s.noted(msg.Key, msg.Err)

	if msg.Err != nil {
		return nil
	}

	s.keepRow()

	if total, more := s.playlists.Length(); !more {
		s.rt.Lineup.Tallied(msg.Key, total)
	}

	return s.Load()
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
