// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
)

// TestDrawPlaylistsTab covers the Playlists panel: its list with a zone per row and the List and
// Grid buttons, its grid with a zone per card, and the playlist detail while it is open.
func TestDrawPlaylistsTab(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")
	st := youtubeBoardPlayback()
	area := mainPanelRect(layout.FullMinWidth, 36)

	draw := func() *canvas.Canvas {
		cv := canvas.New(layout.FullMinWidth, 36, pal.Base)
		drawPlaylistsTab(cv, &area, &st, &vw, pal)

		return cv
	}

	tags := func(cv *canvas.Canvas) map[any]bool {
		found := map[any]bool{}
		for _, zone := range cv.Zones() {
			found[zone.Tag] = true
		}

		return found
	}

	list := tags(draw())
	assert.True(t, list[playlistRowZone{index: 0}])
	assert.True(t, list[playlistToggleZone{grid: true}])
	assert.True(t, list[sourcePickerZone{}])

	vw.lists.grid.Toggle(vw.lists.playlists, &vw.lists.list)

	grid := draw()
	assert.True(t, tags(grid)[playlistCardZone{index: 0}])
	assert.Contains(t, grid.Plain(), "412 videos")

	vw.lists.detail = likedMusicDetail(t)
	assert.Contains(t, draw().Plain(), albumdetail.BackHint)
}

// TestPlaylistsHead covers the top border of the Playlists panel: its title, the room its count
// keeps, the one order playlists list in, and the button that shows.
func TestPlaylistsHead(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "playlists-120x36.txt")

	head := playlistsHead(&vw, layout.FullMinWidth-layout.SidebarWidth, true, pal)

	assert.Equal(t, playlistsTitle, head.Title)
	assert.Equal(t, playlistCountCells, head.CountCells)
	assert.True(t, head.Grid)
	require.Len(t, head.Menus, 5)
	assert.Equal(t, "Recently added ▾", head.Menus[4].Text)
}

// TestPlaylistEnds covers the rows of the Playlists view's listing that hold no playlist: the
// loading row, which names the source, the row of a listing that holds none, and the row that
// creates a playlist after the last of gofi's own.
func TestPlaylistEnds(t *testing.T) {
	t.Parallel()

	lists := newPlaylistsState(t.Context())
	lists.source = youtubeDisplay

	ends := playlistEnds(lists)
	assert.Nil(t, ends.Last)
	assert.Equal(t, loadingPlaylistsCopy+youtubeDisplay, ends.Loading)
	assert.Equal(t, noPlaylistsCopy, ends.Empty)

	lists.creates = true
	require.NotNil(t, playlistEnds(lists).Last)
	assert.Equal(t, newPlaylistRow(), *playlistEnds(lists).Last)
}
