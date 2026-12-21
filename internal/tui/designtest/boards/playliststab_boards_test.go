// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestDrawPlaylistsTab covers the Playlists panel. Its list has a zone per row, with the List and
// Grid buttons and the source picker, and its grid has a zone per card. The playlist detail shows
// with its back hint while it is open.
func TestDrawPlaylistsTab(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		board := "playlists-120x36"
		r := buildOf(t, board)(t, board, layout.FullMinWidth, 36)

		// zone names the zone under the first cell of a text the frame shows by its tag's type and
		// fields, such as playlists.rowZone{Index:0}.
		zone := func(text string) string {
			tag, marked := designtest.ZoneAt(t, r.Screen().Frame(), text)
			require.True(t, marked, "%q is in a zone", text)

			return fmt.Sprintf("%T%+v", tag, tag)
		}

		assert.Equal(t, "playlists.rowZone{Index:0}", zone("Liked Music"), "the first row is a row of the list")
		assert.Equal(t, "playlists.toggleZone{Grid:true}", zone("▦ Grid"))
		assert.Equal(t, "menu.pickerZone{Menu:1}", zone("YouTube ▾"), "the source picker, the bar's first")

		r.Click(r.Cell("▦ Grid"))
		assert.Contains(t, r.Frame(), "412 videos")
		assert.Equal(t, "playlists.cardZone{Index:0}", zone("Liked Music"), "the first card is a card of the grid")

		r.Click(r.Cell("≡ List"))
		r.Press(keymap.Enter)
		assert.Contains(t, r.Frame(), detail.BackHint)
		assert.NotContains(t, r.Frame(), "YouTube ▾", "the detail shows no pickers")
	})
}
