// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestCardCell covers a card reading the cells a row holds and nothing for the cells a row
// still loading lacks.
func TestCardCell(t *testing.T) {
	t.Parallel()

	row := table.Row{
		Cells: []string{"Dummy", "Portishead", "1994"}, Note: nil, Playing: false, Pending: false, Favorite: false,
		Failed: false,
	}
	short := table.Row{
		Cells: []string{style.GlyphPending}, Note: nil, Playing: false, Pending: true, Favorite: false, Failed: false,
	}

	assert.Equal(t, "Dummy", cardCell(&row, CellTitle))
	assert.Equal(t, "Portishead", cardCell(&row, CellArtist))
	assert.Equal(t, "1994", cardCell(&row, CellYear))
	assert.Empty(t, cardCell(&short, CellArtist))
}

// TestCardTile covers the size of a card's cover: its art's width and height in cells.
func TestCardTile(t *testing.T) {
	t.Parallel()

	assert.Equal(t, artwork.TileSize{Cols: cardWidth, Rows: cardArtRows}, CardTile())
}
