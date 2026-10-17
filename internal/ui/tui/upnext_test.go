// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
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

// TestLiveEntryLength covers a radio station queued after the current track: the mini player's
// up next list, the Up next panel and the Queue view read live in place of its length, in the
// text-dim lengths are drawn in, and leave it out of the minutes.
func TestLiveEntryLength(t *testing.T) {
	t.Parallel()

	st := designState()
	station := playback.Entry{
		Item: playback.Item{Source: sources.RadioKey, Ref: "http://radio.example", Title: "Dead Air"}, ID: 99,
	}
	st.Queue = append(st.Queue[:st.Index()+1:st.Index()+1], station)
	pal := gofiPalette(t)

	vw := designView(t, "compact-albums")
	// The cursor sits past the one entry up next, so its row shows unhighlighted.
	vw.cursor = 1
	cv := render(60, 12, &st, &vw, pal)
	rows := strings.Split(cv.Plain(), "\n")

	assert.Equal(t, "  UP NEXT                                         1 · live", strings.TrimRight(rows[1], " "))
	assert.Equal(t, "   1 Dead Air                                         live", strings.TrimRight(rows[2], " "))
	assert.Equal(t, pal.dim, cv.StyleAt(strings.Index(rows[2], "live"), 2), "live is drawn as lengths are")

	wide := designView(t, "compact-albums")
	frame := render(200, 50, &st, &wide, pal).Plain()
	assert.Contains(t, frame, "Up next 1 · live")
	assert.Regexp(t, `Dead Air +live`, frame)
}
