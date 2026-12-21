// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package upnext

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// TestQueueSummary covers the up next summary of the entries after the current one, and of the
// whole queue while nothing is current. Live entries count without a length, and entries that are
// all live read as live.
func TestQueueSummary(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	assert.Equal(t, "12 · 1 h 5 min", summary(st.UpNext()))

	idle := playback.State{Queue: st.Queue}
	assert.Equal(t, "13 · 1 h 11 min", summary(idle.UpNext()))

	station := queue.Entry{Item: queue.Item{Source: source.RadioKey, Title: "Dead Air"}, ID: 99}
	assert.Equal(t, "1 · live", summary([]queue.Entry{station}), "live entries alone read as live")
	assert.Equal(t, "2 · 6 min", summary([]queue.Entry{st.Queue[0], station}), "live entries count, untimed")

	board := designtest.QueueState()
	groove := queue.Item{Source: source.RadioKey, Ref: "http://radio.example/groove", Title: "Groove Salad"}
	stations := []queue.Entry{{Item: groove, ID: 1}, {Item: groove, ID: 2}}
	mixed := []queue.Entry{board.Queue[0], {Item: groove, ID: 99}, board.Queue[1]}

	assert.Equal(t, "2 · live", summary(stations), "the summary of stations")
	assert.Equal(t, "3 · 11 min", summary(mixed), "the summary of tracks and a station")
}

// TestDrawQueueArea covers the mini player's up next list:
//   - the header and its summary.
//   - the entries after the current one, with their lengths.
//   - the cursor's row in the selection colors.
//   - each row taking its zone.
func TestDrawQueueArea(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.State()
	cv := canvas.New(100, 14, pal.Base)

	DrawMiniQueue(cv, &st, 1, 10, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "  UP NEXT                                                                          12 · 1 h 5 min   ", rows[1])
	assert.Equal(t, "   1 Man Next Door                                                                           5:55   ", rows[2])
	assert.Equal(t, "   8 Sour Times                                                                              4:11   ", rows[9])
	assert.Equal(t, pal.Cursor, cv.StyleAt(0, 3), "the cursor's row")

	zones := cv.Zones()

	zone, found := zones.At(50, 3)
	require.True(t, found)
	assert.Equal(t, RowZone{Index: 1}, zone.Tag)
}
