// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestUpNextZones covers the zones of the up next entries: each entry's row from
// the info column to the text's end holds the entry's ID, so a double-click plays it, and the
// rows around the list hold none.
func TestUpNextZones(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	zones := nowViewCanvas(t, nowViewBoardWidth, nowViewBoardHeight, &st).Zones()
	next := st.UpNext()

	require.Len(t, zones, upNextMax)

	for i := range upNextMax {
		zone, ok := zones.At(nowViewTextCol, 15+i)
		require.True(t, ok, "entry %d", i+1)
		assert.Equal(t, upNextZone{id: next[i].ID}, zone.Tag)
		assert.Equal(t, nowViewBoardWidth-nowViewTextCol-style.BorderCells, zone.Width, "entry %d", i+1)
	}

	for _, row := range []int{14, 21} {
		_, ok := zones.At(nowViewTextCol, row)
		assert.False(t, ok, "row %d", row)
	}
}

// TestMarkUpNext covers an entry with no room for its row marking nothing.
func TestMarkUpNext(t *testing.T) {
	t.Parallel()

	cv := canvas.New(4, 1, designtest.Palette(t).Base)
	markUpNext(cv, 3, 3, 0, 1, &Zones{UpNext: func(id uint64) any { return upNextZone{id: id} }})
	assert.Empty(t, cv.Zones())
}
