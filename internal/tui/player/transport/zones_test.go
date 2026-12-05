// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package transport

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestMarkTransport covers the zones of the controls in the full layout's wide spacing, the
// compact spacing and the plain button:
//   - each mode icon's and the star's two cells.
//   - each skip control's glyphs and a cell either side.
//   - the boxed button across its three rows.
//   - no two zones sharing a cell.
func TestMarkTransport(t *testing.T) {
	t.Parallel()

	for _, tr := range []Transport{
		{Center: 59, Row: 2, Gap: WideModeGap, Boxed: true},
		{Center: 37, Row: 2, Gap: ModeGap, Boxed: true},
		{Center: 18, Row: 2, Gap: ModeGap, Boxed: false},
	} {
		cv := canvas.New(120, 5, canvas.Style{})
		markTransport(cv, tr)

		zones := cv.Zones()
		require.Len(t, zones, 6)

		for i := range zones {
			for j := i + 1; j < len(zones); j++ {
				assert.False(t, overlap(&zones[i], &zones[j]), "%v and %v", zones[i].Tag, zones[j].Tag)
			}
		}

		for col, key := range map[int]string{
			tr.ShuffleCol(): "s", tr.ShuffleCol() + 1: "s", tr.prevCol() - 1: "p", tr.prevCol() + skipWidth: "p",
			tr.nextCol() - 1: "n", tr.nextCol() + skipWidth: "n", tr.repeatStart(): "r", tr.repeatStart() + 1: "r",
			tr.Center: keymap.Space,
		} {
			zone, ok := zones.At(col, tr.Row)
			require.True(t, ok, "column %d", col)
			assert.Equal(t, ControlZone{Key: key}, zone.Tag, "column %d", col)
		}

		for _, col := range []int{tr.starStart(), tr.starStart() + 1} {
			zone, ok := zones.At(col, tr.Row)
			require.True(t, ok, "column %d", col)
			assert.Equal(t, FavoriteZone{}, zone.Tag, "column %d", col)
		}

		zone, ok := zones.At(tr.Center, tr.Row-1)
		assert.Equal(t, tr.Boxed, ok && zone.Tag == ControlZone{Key: keymap.Space}, "the box's top row")
	}
}

// overlap reports whether two zones share a cell.
func overlap(a, b *canvas.Zone) bool {
	ar, br := a.Cells, b.Cells

	return ar.Col < br.Col+br.Width && br.Col < ar.Col+ar.Width && ar.Row < br.Row+br.Height && br.Row < ar.Row+ar.Height
}
