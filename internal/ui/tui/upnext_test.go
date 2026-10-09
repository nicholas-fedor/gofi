// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestQueueAreaRightEdge covers the title bar, the up next header and the queue lengths
// ending where the player ends: two cells from the edge below 80 columns and three from it.
func TestQueueAreaRightEdge(t *testing.T) {
	t.Parallel()

	st := designState()
	got := renderRows(t, 100, 20, &st)

	assert.Equal(t, "?   ", got[0][len(got[0])-4:])
	assert.Equal(t, "12 · 65 min   ", string([]rune(got[1])[100-14:]))
	assert.Equal(t, "5:55   ", got[2][len(got[2])-7:])
	assert.Equal(t, "6:05   ", got[18][len(got[18])-7:])
}

// TestUpNext covers the up next list starting after the current entry, and holding the whole
// queue when nothing is current.
func TestUpNext(t *testing.T) {
	t.Parallel()

	st := designState()
	assert.Len(t, upNext(&st), len(st.Queue)-1)

	idle := playback.State{Queue: st.Queue}
	assert.Len(t, upNext(&idle), len(st.Queue))
	assert.Equal(t, "13 · 71 min", queueSummary(upNext(&idle)))
}
