// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// trackSource returns a connected source with key and name that browses through browser.
func trackSource(key, name string, browser source.Browser) source.Connection {
	return withCapabilities(source.Connection{
		Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key, Status: source.StatusConnected,
		InSearch: true,
	})
}

// newPartTracks returns a Tracks view as the model makes it, in a panel height cells tall. It lists
// under a lineup of srcs of its own, with the first active. Favorites only lists liked, or nothing
// when it is nil. A controller mock with no expectations drives it. The view has not been opened,
// so it lists nothing yet.
//
// Parameters:
//   - t: the test.
//   - height: the height of the panel, border included.
//   - liked: what lists the favorite tracks, or nil while gofi keeps no favorites.
//   - srcs: the sources.
//
// Returns:
//   - *tracks.State: the view.
//   - *sourcelist.Follower: the sources it lists from.
//   - *mocks.MockControls: the controller mock.
func newPartTracks(t *testing.T, height int, liked *library.TracksBrowser, srcs ...source.Connection) (
	*tracks.State, *sourcelist.Follower, *mocks.MockControls,
) {
	t.Helper()

	follower := sourcelist.NewFollower(srcs)
	set := active.NewSources(t.Context(), follower)
	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()

	var favs panelview.FavoriteLister
	if liked != nil {
		favs = liked
	}

	state := tracks.New(&panelview.Runtime{
		Player: ctrl,
		Lineup: set.ForTab(sourcelist.CountTracks, &log, tracks.Title),
		Call:   testCall(t),
		Load: func(
			string, uint64, func(ctx context.Context) ([]queue.Item, error),
			func(ctx context.Context, items []queue.Item) error,
		) tea.Cmd {
			require.Fail(t, "the test loads no album")

			return nil
		},
		Favorites: favs,
		State:     nil,
		Gone:      nil,
	})

	area := layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: height}
	require.Nil(t, state.Resize(area), "a view that is not open asks nothing")

	return state, follower, ctrl
}

// boardTrackView returns the Tracks view the 120x36 board shows. It lists the local files with the
// board's first page landed, a total of 8,412 tracks and the cursor on Reckoner. The second page
// the view asks for stays in flight.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *tracks.State: the view.
func boardTrackView(t *testing.T) *tracks.State {
	t.Helper()

	browser := &library.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: library.BoardTracks(), Queries: nil,
		Total: library.TracksTotal,
	}
	state, _, _ := newPartTracks(t, layout.PanelHeight(36), nil, trackSource(source.LocalKey, localName, browser))

	cmd := state.Open()
	require.NotNil(t, cmd)

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		msg = batch[0]()
	}

	follow, ok := state.Update(msg)
	require.True(t, ok)
	require.Nil(t, follow, "the rows around the cursor have loaded")

	picked, ok := state.Click(tracks.RowZone{Index: library.TracksCursor})
	require.True(t, ok)
	require.Nil(t, picked)

	return state
}

// titleOf returns a tab's name, as the view's table of tabs holds it.
//
// Parameters:
//   - open: the tab.
//
// Returns:
//   - string: the name.
func titleOf(open panelview.TabNumber) string {
	vw := view{tabs: tabSpecs()}

	return vw.spec(open).tab.Title
}

// TestCountKind covers what the sidebar counts in each view: the kind each library view lists,
// albums in the views that list no one kind, and albums while a view shows in the open one's
// place.
func TestCountKind(t *testing.T) {
	t.Parallel()

	// tests lists a view with what it counts.
	tests := []struct {
		name     string
		open     panelview.TabNumber
		covered  func(vw *view)
		expected sourcelist.CountKind
	}{
		{name: "artists", open: panelview.TabArtists, expected: sourcelist.CountArtists},
		{name: "albums", open: panelview.TabAlbums, expected: sourcelist.CountAlbums},
		{name: "tracks", open: panelview.TabTracks, expected: sourcelist.CountTracks},
		{name: "playlists", open: panelview.TabPlaylists, expected: sourcelist.CountPlaylists},
		{name: "queue", open: panelview.TabQueue, expected: sourcelist.CountAlbums},
		{name: "radio", open: panelview.TabRadio, expected: sourcelist.CountAlbums},
		{name: "sources", open: panelview.TabSources, expected: sourcelist.CountAlbums},
		{name: "search", open: panelview.TabArtists, covered: func(vw *view) { vw.search = shownSearch(t) }, expected: sourcelist.CountAlbums},
		{name: "now playing", open: panelview.TabTracks, covered: func(vw *view) {
			vw.nowPlaying = nowplaying.New(nil, nowplaying.Deps{})
			vw.nowPlaying.Show()
		}, expected: sourcelist.CountAlbums},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := designView(t, "albums-120x36-playing")
			vw.tab = tt.open

			if tt.covered != nil {
				tt.covered(&vw)
			}

			assert.Equal(t, tt.expected, vw.countKind())
		})
	}
}
