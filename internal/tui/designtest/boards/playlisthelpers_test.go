// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/sourcelist"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// boardPlaylistLineup lists the sources a board's Playlists view lists, as the view's lineup does.
type boardPlaylistLineup func() []playlistsview.Source

// PlaylistSources returns the sources as connections, in the listed order.
//
// Returns:
//   - []source.Connection: the sources.
func (f boardPlaylistLineup) PlaylistSources() []source.Connection {
	listed := f()
	conns := make([]source.Connection, 0, len(listed))

	for i := range listed {
		conns = append(conns, source.Connection{
			Lists: listed[i].Lists, Warm: listed[i].Warm, Refresh: listed[i].Refresh, Key: listed[i].Key,
			Name: listed[i].Name, Status: listed[i].Status,
		})
	}

	return conns
}

// PlaylistTotal returns the count of the source with key, as listed.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count.
//   - bool: whether it is counted.
func (f boardPlaylistLineup) PlaylistTotal(key string) (int, bool) {
	for _, src := range f() {
		if src.Key == key {
			return src.Count, src.Counted
		}
	}

	return 0, false
}

// boardPlaylistsView returns the Playlists view of a board of width by height cells, listing one
// source. The view holds gofi's own playlists from lib. Its first page has landed, and the cursor
// is on a row. The rows of gofi's own lists name their sources as the Playlists boards' sidebar
// lists them. Recently played counts from [playliststest.RecentNow]. The built-in lists are src's when
// it is gofi's own playlists.
//
// Parameters:
//   - t: the test.
//   - width: the board's width.
//   - height: the board's height.
//   - src: the source the view lists.
//   - lib: gofi's own playlists, or nil.
//   - cursor: the row under the cursor.
//
// Returns:
//   - *playlistsview.State: the view.
func boardPlaylistsView(
	t *testing.T, width, height int, src playlistsview.Source, lib detail.Library, cursor int,
) *playlistsview.State {
	t.Helper()

	var builtins detail.Builtins
	if lister, ok := src.Lists.(*playliststest.PlaylistLister); ok && src.Key == source.PlaylistsKey {
		builtins = lister
	}

	log := zerolog.Nop()
	set := active.NewSources(t.Context(), sourcelist.NewFollower(nil))
	s := playlistsview.New(&panelview.Runtime{
		Ctx: t.Context(), Run: ask.Under(t.Context()), Player: mocks.NewMockControls(t),
		Lineup:    set.ForTab(sourcelist.CountPlaylists, &log, playlistsview.Title),
		Favorites: nil, Call: nil, Load: nil, State: nil, Gone: nil, Now: playliststest.RecentNow,
	}, playlistsview.Deps{
		Library: lib, Builtins: builtins, Sources: boardPlaylistLineup(func() []playlistsview.Source { return boardPlaylistSources(src) }),
		Load: nil, SourceName: func(key string) string {
			return listedOf(t, playlistsLineup(), (*accountstest.Accounts)(nil)).SourceName(key)
		},
	})

	settlePlaylists(t, s, s.Resize(layout.Rect{
		Col: 0, Row: 0, Width: layout.MainPanel(width, height).Width, Height: layout.PanelHeight(height),
	}))
	settlePlaylists(t, s, s.Choose(src.Key))

	if cursor > 0 {
		cmd, ok := s.Click(playlistsview.RowZone{Index: cursor})
		require.True(t, ok)
		settlePlaylists(t, s, cmd)
	}

	return s
}

// boardPlaylistSources returns the sources the Playlists boards' source menu lists, with src's
// playlists at its own key, or src alone after them when the menu does not list it.
//
// Parameters:
//   - src: the source the board's view lists.
//
// Returns:
//   - []playlistsview.Source: the sources, in the menu's order.
func boardPlaylistSources(src playlistsview.Source) []playlistsview.Source {
	menu := boardPlaylistMenu()
	listed := make([]playlistsview.Source, 0, len(menu)+1)
	found := false

	for _, entry := range menu {
		item := playlistsview.Source{
			Lists: nil, Warm: nil, Refresh: nil, Key: entry.Key, Name: entry.Name, Count: entry.Count,
			Status: entry.Status, Counted: entry.Counted,
		}

		if entry.Key == src.Key {
			item.Lists, item.Warm, item.Name, found = src.Lists, src.Warm, src.Name, true
		}

		listed = append(listed, item)
	}

	if !found {
		listed = append(listed, src)
	}

	return listed
}

// openBoardPlaylist opens the detail of the playlist under a Playlists view's cursor and lands its
// tracks. Then it moves the detail's cursor down to a track.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cursor: the track under the detail's cursor.
func openBoardPlaylist(t *testing.T, s *playlistsview.State, cursor int) {
	t.Helper()

	cmd, _ := s.Key(keymap.Enter, "")
	settlePlaylists(t, s, cmd)
	require.True(t, s.Loaded())

	for range cursor {
		cmd, _ = s.Key(keymap.Down, "")
		settlePlaylists(t, s, cmd)
	}
}

// settlePlaylists runs cmd and every command it leads to, handing each message to the Playlists
// view. The pages and tracks the view asks for land that way.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the command, or nil.
func settlePlaylists(t *testing.T, s *playlistsview.State, cmd tea.Cmd) {
	t.Helper()

	pending := []tea.Cmd{cmd}

	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			pending = append(pending, msg...)
		default:
			follow, _ := s.Update(msg)
			pending = append(pending, follow)
		}
	}
}
