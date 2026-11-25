// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"context"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// newModelArtists returns the Artists view over the browsers as the model makes it, before it first
// opens. The first browser is the local files, and the others are servers. The view lists under a
// lineup of its own. Its work runs at once under the test's context, and a mock controller with no
// expectations drives it.
//
// Parameters:
//   - t: the test.
//   - height: the height of the panel, border included.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *artists.State: the view.
//   - *sourcelist.Follower: the sources it lists from.
//   - *mocks.MockControls: the controller mock.
func newModelArtists(
	t *testing.T, height int, browsers ...source.Browser,
) (*artists.State, *sourcelist.Follower, *mocks.MockControls) {
	t.Helper()

	list := make([]source.Connection, 0, len(browsers))
	for i, browser := range browsers {
		key, name := source.LocalKey, localName
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		list = append(list, library.WithCapabilities(&source.Connection{
			Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key,
			Status: source.StatusUnchecked, InSearch: true,
		}))
	}

	follower := sourcelist.NewFollower(list)
	set := active.NewSources(t.Context(), follower)
	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()
	run := testRun(t)

	s := artists.New(&panelview.Runtime{
		Player:    ctrl,
		Lineup:    set.ForTab(sourcelist.CountArtists, &log, artists.Title),
		Favorites: nil,
		Call:      testCall(t),
		Load: func(
			key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
			act func(ctx context.Context, items []queue.Item) error,
		) tea.Cmd {
			return run(func(ctx context.Context) tea.Msg {
				loaded, err := items(ctx)
				if err != nil {
					return active.TracksMsg{LoadErr: err, PlayErr: nil, Key: key, Gen: gen, Playlist: false}
				}

				return active.TracksMsg{LoadErr: nil, PlayErr: act(ctx, loaded), Key: key, Gen: gen, Playlist: false}
			})
		},
		State: nil,
		Gone:  nil,
	}, func() catalog.AlbumSort { return catalog.SortYear })
	s.Resize(layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: height})

	return s, follower, ctrl
}

// openModelArtists opens an Artists view on its lineup's active source, as the model does.
//
// Parameters:
//   - s: the view.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func openModelArtists(s *artists.State) tea.Cmd {
	return s.Open()
}

// settleModelArtists runs cmd and every command the messages it delivers start, until no command is
// left. It feeds the Artists view's own messages to s. It unpacks batches, as the program would.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, such as an [active.TracksMsg], in order.
func settleModelArtists(t *testing.T, s *artists.State, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	pending := []tea.Cmd{cmd}

	var others []tea.Msg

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
			follow, ok := s.Update(msg)
			if !ok {
				others = append(others, msg)
			}

			pending = append(pending, follow)
		}
	}

	return others
}

// artistsBoardState returns the Artists view as the Artists board shows it: the local files
// listed, Massive Attack under the artist cursor, and Mezzanine under the album cursor with the
// Albums column in focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *artists.State: the view.
//   - *mocks.MockControls: the controller mock.
//   - *library.ArtistsBrowser: the local files.
func artistsBoardState(t *testing.T) (*artists.State, *mocks.MockControls, *library.ArtistsBrowser) {
	t.Helper()

	files := library.ArtistsBoard()
	s, _, ctrl := newModelArtists(t, layout.PanelHeight(36), files)

	settleModelArtists(t, s, openModelArtists(s))

	keys := make([]string, 0, library.ArtistsArtistRow+3)
	for range library.ArtistsArtistRow {
		keys = append(keys, keymap.Down)
	}

	for _, key := range append(keys, keymap.Right, "j", "j") {
		cmd, ok := s.Key(key, "")
		require.True(t, ok, "the view takes %s", key)

		settleModelArtists(t, s, cmd)
	}

	return s, ctrl, files
}

// artistsAddingBoardState returns the Artists view as its adding board shows it: the Artists
// board's state, with a on Massive Attack adding its five albums, the first on its way, and the
// focus back on the Albums column.
//
// Returns:
//   - *artists.State: the view.
func artistsAddingBoardState(t *testing.T) *artists.State {
	t.Helper()

	s, _, _ := artistsBoardState(t)

	for _, key := range []string{keymap.Left, keymap.Add} {
		cmd, ok := s.Key(key, "")
		require.True(t, ok, "the view takes %s", key)

		if cmd != nil {
			// The albums are listed, and the first album's add is left on its way.
			_, ok = s.Update(cmd())
			require.True(t, ok)
		}
	}

	_, ok := s.Key(keymap.Right, "")
	require.True(t, ok)

	return s
}
