// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestDrawAlbumGridSourceMenu covers the source menu hanging over the grid while it is open, as
// it does over the list.
func TestDrawAlbumGridSourceMenu(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		board := "albums-120x36-source-menu"
		plain := localAlbumsBoard(keymap.ViewToggle, keymap.SourceMenu)(t, board, layout.FullMinWidth, 36).Frame()

		for _, entry := range designMenu() {
			assert.Contains(t, plain, entry.Name)
		}
	})
}

// TestSourceMenuFrame covers the open menu at 80x24 drawing over the album rows under it and
// leaving the rest of the frame as the closed menu draws it.
func TestSourceMenuFrame(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		board := "albums-80x24-source-menu"
		r := buildOf(t, board)(t, board, 80, 24)
		openRows := r.Lines()

		r.Press(keymap.Esc)

		closedRows := r.Lines()

		for row := range openRows {
			if row >= 3 && row <= 8 {
				assert.NotEqual(t, closedRows[row], openRows[row], "row %d holds the menu", row)

				continue
			}

			assert.Equal(t, closedRows[row], openRows[row], "row %d", row)
		}

		assert.Contains(t, closedRows[5], "Massive Attack                1998")
	})
}
