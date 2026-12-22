// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active_test

import (
	"context"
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
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	artistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	tracksview "github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// testCall returns the call the views report their failures through, which runs the call under the
// test's context when its command runs.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - ask.Call: the call.
func testCall(t *testing.T) ask.Call {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(t.Context())
			if err != nil {
				return ask.CallFailedMsg{Err: err}
			}

			return nil
		}
	}
}

// noLoad returns the load of what a key acts on for a view that loads nothing, which fails the test
// when it is called.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(string, uint64, func(context.Context) ([]queue.Item, error), func(context.Context,
//     []queue.Item) error) tea.Cmd: the load.
func noLoad(t *testing.T) func(
	string, uint64, func(ctx context.Context) ([]queue.Item, error), func(ctx context.Context, items []queue.Item) error,
) tea.Cmd {
	t.Helper()

	return func(
		string, uint64, func(ctx context.Context) ([]queue.Item, error),
		func(ctx context.Context, items []queue.Item) error,
	) tea.Cmd {
		require.Fail(t, "the test loads no album")

		return nil
	}
}

// newArtists returns the Artists view over the local files' browser as the TUI makes it.
//
// The view has not opened yet, and lists under a lineup of its own. Its work runs at once under the
// test's context, and a mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//   - height: the height of the panel, border included.
//   - browser: the local files' browser.
//
// Returns:
//   - *artistsview.State: the view.
//   - *sourcelist.Follower: the sources it lists from.
func newArtists(t *testing.T, height int, browser source.Browser) (*artistsview.State, *sourcelist.Follower) {
	t.Helper()

	follower := sourcelist.NewFollower(rig.Over(browser))
	set := active.NewSources(t.Context(), follower)
	log := zerolog.Nop()

	s := artistsview.New(&panelview.Runtime{
		Player:    mocks.NewMockControls(t),
		Lineup:    set.ForTab(sourcelist.CountArtists, &log, artistsview.Tab().Title),
		Favorites: nil,
		Call:      testCall(t),
		Load:      noLoad(t),
		State:     nil,
		Gone:      nil,
	}, func() catalog.AlbumSort { return catalog.SortYear })
	s.Resize(layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: height})

	return s, follower
}

// settleArtists runs a command and every command the messages it delivers start, until no command is
// left.
//
// It hands the Artists view its own messages, unpacking batches, and drops the others.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the first command, or nil.
func settleArtists(t *testing.T, s *artistsview.State, cmd tea.Cmd) {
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

// newTracks returns a Tracks view as the TUI makes it, in a panel height cells tall.
//
// It lists under a lineup of its own made of the sources passed in, with the first active. The favorites toggle
// lists the liked items, with names sorted by the default articles. A controller mock with no expectations drives
// it, and it lists nothing yet.
//
// Parameters:
//   - t: the test.
//   - height: the height of the panel, border included.
//   - liked: what lists the favorite tracks.
//   - srcs: the sources.
//
// Returns:
//   - *tracksview.State: the view.
//   - *sourcelist.Follower: the sources it lists from.
func newTracks(t *testing.T, height int, liked *library.TracksBrowser, srcs ...source.Connection) (
	*tracksview.State, *sourcelist.Follower,
) {
	t.Helper()

	follower := sourcelist.NewFollower(srcs)
	set := active.NewSources(t.Context(), follower)
	log := zerolog.Nop()

	state := tracksview.New(&panelview.Runtime{
		Player:    mocks.NewMockControls(t),
		Lineup:    set.ForTab(sourcelist.CountTracks, &log, tracksview.Tab().Title),
		Call:      testCall(t),
		Load:      noLoad(t),
		Favorites: liked,
		Articles:  catalog.DefaultArticles,
		State:     nil,
		Gone:      nil,
	})

	area := layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: height}
	require.Nil(t, state.Resize(area), "a view that is not open asks nothing")

	return state, follower
}

// landTracks runs a command and every command the pages it delivers start, and gives each page to the
// view.
//
// It runs until no command is left, unpacking batches.
//
// Parameters:
//   - t: the test.
//   - state: the view.
//   - cmd: the first command, or nil.
func landTracks(t *testing.T, state *tracksview.State, cmd tea.Cmd) {
	t.Helper()

	pending := []tea.Cmd{cmd}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		msg := next()
		if batch, ok := msg.(tea.BatchMsg); ok {
			pending = append(pending, batch...)

			continue
		}

		follow, ok := state.Update(msg)
		require.True(t, ok, "%T is the view's", msg)

		pending = append(pending, follow)
	}
}
