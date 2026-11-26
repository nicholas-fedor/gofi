// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
)

// TestDrawPlaylistsTab covers the Playlists panel. Its list has a zone per row, with the List and
// Grid buttons and the source picker. Its grid has a zone per card. The playlist detail shows with
// its back hint while it is open.
func TestDrawPlaylistsTab(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		board := "playlists-120x36"
		r := buildOf(t, board)(t, board, layout.FullMinWidth, 36)

		// tags returns the tags of the zones drawn.
		tags := func(cv *canvas.Canvas) map[any]bool {
			found := map[any]bool{}
			for _, zone := range cv.Zones() {
				found[zone.Tag] = true
			}

			return found
		}

		list := tags(r.Canvas())
		assert.True(t, list[playlistsview.RowZone{Index: 0}])
		assert.True(t, list[playlistsview.ToggleZone{Grid: true}])
		assert.True(t, list[menu.PickerZone{Menu: menu.SourcePicker}])

		r.Click(r.Cell("▦ Grid"))

		grid := r.Canvas()
		assert.True(t, tags(grid)[playlistsview.CardZone{Index: 0}])
		assert.Contains(t, grid.Plain(), "412 videos")

		r.Click(r.Cell("≡ List"))
		r.Press(keymap.Enter)

		page := r.Canvas()
		assert.Contains(t, page.Plain(), detail.BackHint)
		assert.False(t, tags(page)[menu.PickerZone{Menu: menu.SourcePicker}], "the detail shows no pickers")
	})
}
