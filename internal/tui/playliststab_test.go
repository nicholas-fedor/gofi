// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
)

// TestDrawPlaylistsTab covers the Playlists panel. Its list has a zone per row, with the List and
// Grid buttons and the source picker. Its grid has a zone per card. The playlist detail shows with
// its back hint while it is open.
func TestDrawPlaylistsTab(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")
	st := playlists.YouTubePlayback()
	area := layout.MainPanel(layout.FullMinWidth, 36)

	// draw draws the panel on a canvas of the board's size.
	draw := func() *canvas.Canvas {
		cv := canvas.New(layout.FullMinWidth, 36, pal.Base)
		vw.lists.Draw(cv, &area, vw.frame(&st), pal)

		return cv
	}

	// tags returns the tags of the zones drawn.
	tags := func(cv *canvas.Canvas) map[any]bool {
		found := map[any]bool{}
		for _, zone := range cv.Zones() {
			found[zone.Tag] = true
		}

		return found
	}

	list := tags(draw())
	assert.True(t, list[playlistsview.RowZone{Index: 0}])
	assert.True(t, list[playlistsview.ToggleZone{Grid: true}])
	assert.True(t, list[menu.PickerZone{Menu: menu.Sources}])

	settlePlaylists(t, vw.lists, clickPlaylists(t, vw.lists, playlistsview.ToggleZone{Grid: true}))

	grid := draw()
	assert.True(t, tags(grid)[playlistsview.CardZone{Index: 0}])
	assert.Contains(t, grid.Plain(), "412 videos")

	settlePlaylists(t, vw.lists, clickPlaylists(t, vw.lists, playlistsview.ToggleZone{Grid: false}))
	openBoardPlaylist(t, vw.lists, 0)

	page := draw()
	assert.Contains(t, page.Plain(), detail.BackHint)
	assert.False(t, tags(page)[menu.PickerZone{Menu: menu.Sources}], "the detail shows no pickers")
}

// clickPlaylists hands a click to a Playlists view, failing the test when the view does not take
// it.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - tag: the tag of the zone.
//
// Returns:
//   - tea.Cmd: the command the click starts.
func clickPlaylists(t *testing.T, s *playlistsview.State, tag any) tea.Cmd {
	t.Helper()

	cmd, ok := s.Click(tag)
	require.True(t, ok, "the Playlists view takes %#v", tag)

	return cmd
}

// focusedTrack returns the track under the cursor of the Playlists view's detail.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//
// Returns:
//   - catalog.Track: the track.
func focusedTrack(t *testing.T, m *Model) catalog.Track {
	t.Helper()

	row, ok := m.view.lists.Focused()
	require.True(t, ok)

	return row.Track
}
