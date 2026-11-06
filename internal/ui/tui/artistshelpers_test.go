// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
)

// newGlueArtists returns the Artists view over the browsers as the model makes it, before it first
// opens. The first browser is the local files, and the others are servers. The view lists under a
// lineup of its own. Its work runs at once under the test's context, and a mock controller with no
// expectations drives it.
//
// Parameters:
//   - t: the test.
//   - rows: how many list rows each column shows.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *artists.State: the view.
//   - *lineup: the lineup it lists under.
//   - *mocks.MockControls: the controller mock.
func newGlueArtists(
	t *testing.T, rows int, browsers ...source.Browser,
) (*artists.State, *lineup, *mocks.MockControls) {
	t.Helper()

	list := make([]source.Connection, 0, len(browsers))
	for i, browser := range browsers {
		key, name := source.LocalKey, localName
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		list = append(list, withCapabilities(source.Connection{
			Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key,
			Status: source.StatusUnchecked, InSearch: true,
		}))
	}

	set := newLineup(t.Context(), list)
	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()
	run := testRun(t)

	s := artists.New(artists.Deps{
		Lineup: viewLineup{lineup: set, kind: kindArtists},
		Ctrl:   ctrl,
		Order:  func() media.AlbumSort { return media.SortYear },
		Call:   testCall(t),
		Load: func(
			key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
			act func(ctx context.Context, items []playback.Item) error,
		) tea.Cmd {
			return run(func(ctx context.Context) tea.Msg {
				loaded, err := items(ctx)
				if err != nil {
					return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: false}
				}

				return tracksMsg{loadErr: nil, playErr: act(ctx, loaded), key: key, gen: gen, playlist: false}
			})
		},
		Log: &log,
	})
	s.Resize(rows)

	return s, set, ctrl
}

// openGlueArtists opens an Artists view on its lineup's active source, as the model does.
//
// Parameters:
//   - s: the view.
//   - set: the lineup it lists under.
//
// Returns:
//   - tea.Cmd: the commands for the first pages.
func openGlueArtists(s *artists.State, set *lineup) tea.Cmd {
	src, ok := set.active()
	if !ok {
		return s.Open(nil)
	}

	return s.Open(&artists.Source{Browser: src.Browser, Artists: src.Artists, Key: src.Key, Name: src.Name})
}

// settleGlueArtists runs cmd and every command the messages it delivers start, until no command is
// left. It feeds the Artists view's own messages to s. It unpacks batches, as the program would.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
//
// Returns:
//   - []tea.Msg: the messages that were not the view's, such as a tracksMsg, in order.
func settleGlueArtists(t *testing.T, s *artists.State, cmd tea.Cmd) []tea.Msg {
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
//   - *designtest.ArtistsBrowser: the local files.
func artistsBoardState(t *testing.T) (*artists.State, *mocks.MockControls, *designtest.ArtistsBrowser) {
	t.Helper()

	files := designtest.ArtistsBoard()
	s, set, ctrl := newGlueArtists(t, artists.Rows(listRows(36)), files)

	settleGlueArtists(t, s, openGlueArtists(s, set))

	keys := make([]string, 0, designtest.ArtistsArtistRow+3)
	for range designtest.ArtistsArtistRow {
		keys = append(keys, keymap.Down)
	}

	for _, key := range append(keys, keymap.Right, "j", "j") {
		cmd, ok := s.Key(key)
		require.True(t, ok, "the view takes %s", key)

		settleGlueArtists(t, s, cmd)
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
		cmd, ok := s.Key(key)
		require.True(t, ok, "the view takes %s", key)

		if cmd != nil {
			// The albums are listed, and the first album's add is left on its way.
			_, ok = s.Update(cmd())
			require.True(t, ok)
		}
	}

	_, ok := s.Key(keymap.Right)
	require.True(t, ok)

	return s
}

// keyOf hands a key the Artists view takes to it.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts.
func keyOf(t *testing.T, s *artists.State, key string) tea.Cmd {
	t.Helper()

	cmd, ok := s.Key(key)
	require.True(t, ok, "the view takes %s", key)

	return cmd
}
