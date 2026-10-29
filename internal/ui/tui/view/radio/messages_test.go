// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRadioLoad covers the stations arriving in the lister's order and a failure keeping none.
// It also covers the count the title shows for each.
func TestRadioLoad(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)

	assert.Equal(t, boardStations(), s.stations)
	assert.Equal(t, "9 stations", stationCount(s))

	log := zerolog.Nop()
	failing := newWith(t, &fakeLister{stations: nil, err: errRadio}, &fakePlayer{}, time.Now, &log)
	assert.Empty(t, stationCount(failing), "nothing is counted before the stations arrive")

	msg, ok := failing.list()().(stationsMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRadio)

	failing.land(&msg)
	assert.True(t, failing.loaded)
	assert.Empty(t, failing.stations)
	assert.Empty(t, stationCount(failing))

	failing.land(&stationsMsg{err: nil, stations: boardStations()[:1]})
	assert.Equal(t, "1 station", stationCount(failing))
}

// TestRadioLandKeepsCursor covers the cursor staying on its station when the stations land in a
// new order, as a change to the favorites moves them. When its station is gone, the cursor
// stays in range.
func TestRadioLandKeepsCursor(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)
	_, _ = s.Key("down")

	listed := boardStations()
	listed[0], listed[1] = listed[1], listed[0]

	s.land(&stationsMsg{err: nil, stations: listed})
	assert.Equal(t, 0, s.pos.Cursor, "the cursor follows Radio Paradise to the top")

	s.pos.Cursor = 8
	s.land(&stationsMsg{err: nil, stations: listed[:3]})
	assert.Equal(t, 2, s.pos.Cursor, "the cursor stays in range")
}

// TestRadioUpdate covers the view taking its own messages and leaving others.
func TestRadioUpdate(t *testing.T) {
	t.Parallel()

	s := newEmpty(t, time.Now)

	cmd, ok := s.Update(stationsMsg{err: nil, stations: boardStations()})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Len(t, s.stations, len(boardStations()))

	_, ok = s.Update(failMsg{err: nil})
	assert.False(t, ok)
}
