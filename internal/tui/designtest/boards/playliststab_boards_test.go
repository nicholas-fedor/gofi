// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestDrawPlaylistsTab covers the Playlists panel. Its list has a zone per row, with the List and
// Grid buttons and the source picker. Its grid has a zone per card. The playlist detail shows with
// its back hint while it is open.
func TestDrawPlaylistsTab(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")
	lists := tabView[*playlistsview.State](t, &vw.boardParts, panelview.TabPlaylists)
	st := playlists.YouTubePlayback()
	area := layout.MainPanel(layout.FullMinWidth, 36)

	// draw draws the panel on a canvas of the board's size.
	draw := func() *canvas.Canvas {
		cv := canvas.New(layout.FullMinWidth, 36, pal.Base)
		vw.panel.Draw(cv, &area, &st, vw.artwork, pal)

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
	assert.True(t, list[menu.PickerZone{Menu: menu.SourcePicker}])

	settlePlaylists(t, lists, clickPlaylists(t, lists, playlistsview.ToggleZone{Grid: true}))

	grid := draw()
	assert.True(t, tags(grid)[playlistsview.CardZone{Index: 0}])
	assert.Contains(t, grid.Plain(), "412 videos")

	settlePlaylists(t, lists, clickPlaylists(t, lists, playlistsview.ToggleZone{Grid: false}))
	openBoardPlaylist(t, lists, 0)

	page := draw()
	assert.Contains(t, page.Plain(), detail.BackHint)
	assert.False(t, tags(page)[menu.PickerZone{Menu: menu.SourcePicker}], "the detail shows no pickers")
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
