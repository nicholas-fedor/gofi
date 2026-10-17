// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// TestQueueSummary covers the up next summary of the entries after the current one, and of the
// whole queue while nothing is current.
func TestQueueSummary(t *testing.T) {
	t.Parallel()

	st := designState()
	assert.Equal(t, "12 · 65 min", QueueSummary(st.UpNext()))

	idle := playback.State{Queue: st.Queue}
	assert.Equal(t, "13 · 71 min", QueueSummary(idle.UpNext()))

	station := playback.Entry{Item: playback.Item{Source: sources.RadioKey, Title: "Dead Air"}, ID: 99}
	assert.Equal(t, "1 · live", QueueSummary([]playback.Entry{station}), "live entries alone read as live")
	assert.Equal(t, "2 · 6 min", QueueSummary([]playback.Entry{st.Queue[0], station}), "live entries count, untimed")
}

// TestEntryLength covers an entry's length in the up next lists: live for a live entry, and the
// length otherwise, 0:00 when it is unknown.
func TestEntryLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, LiveLength, EntryLength(&playback.Item{Source: sources.RadioKey}))
	assert.Equal(t, "6:05", EntryLength(&playback.Item{Source: sources.LocalKey, Duration: mmss(6, 5)}))
	assert.Equal(t, "0:00", EntryLength(&playback.Item{Source: sources.LocalKey}))
	assert.True(t, IsLive(&playback.Item{Source: sources.RadioKey}))
	assert.False(t, IsLive(&playback.Item{Source: sources.LocalKey}))
}

// TestDrawQueueArea covers the mini player's up next list over a divider labeled at both ends:
// the header and its summary, the entries after the current one with their lengths, the cursor's
// row in the selection colors, and each row and the Next label taking their zones.
func TestDrawQueueArea(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	st := designState()
	cv := canvas.New(100, 14, pal.Base)

	DrawQueueArea(cv, &st, 1, 10, testZones(), pal)
	DrawDivider(cv, 10, pal)
	DrawNextLabel(cv, 10, testZones(), pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "  UP NEXT                                                                             12 · 65 min   ", rows[1])
	assert.Equal(t, "   1 Man Next Door                                                                           5:55   ", rows[2])
	assert.Equal(t, "   8 Sour Times                                                                              4:11   ", rows[9])
	assert.Equal(t, "── Now playing ───────────────────────────────────────────────────────────────────────────── Next ──", rows[10])
	assert.Equal(t, pal.Cursor, cv.StyleAt(0, 3), "the cursor's row")

	zones := cv.Zones()

	zone, found := zones.At(50, 3)
	require.True(t, found)
	assert.Equal(t, upNextRowTag{index: 1}, zone.Tag)

	zone, found = zones.At(94, 10)
	require.True(t, found)
	assert.Equal(t, queueViewTag{}, zone.Tag)
}
