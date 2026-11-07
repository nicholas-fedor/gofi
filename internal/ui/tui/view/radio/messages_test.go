// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio/browse"
)

// TestRadioLoad covers the stations arriving in the lister's order and a failure keeping none.
// It also covers the count the title shows for each.
func TestRadioLoad(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)

	assert.Equal(t, boardStations(), s.stations)
	assert.Equal(t, "9 stations", stationCount(s))

	failing := newWith(t, &fakeLister{stations: nil, err: errRadio}, &fakePlayer{}, time.Now)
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
	_, _ = s.Key("down", "")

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

// TestRadioChanged covers the view following a change to the stations or the favorites, which list
// the stations again once the view has listed them, and leaving the other libraries' changes.
func TestRadioChanged(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)

	for _, kind := range []changes.Kind{changes.KindStations, changes.KindFavorites} {
		cmd, ok := s.Update(view.ChangedMsg{Kind: kind})
		assert.True(t, ok, "%v", kind)

		_, ok = cmd().(stationsMsg)
		assert.True(t, ok, "%v lists the stations again", kind)
	}

	_, ok := s.Update(view.ChangedMsg{Kind: changes.KindHistory})
	assert.False(t, ok, "the plays leave the stations as they are")
}

// TestRadioUpdateRoutes covers the messages the view takes besides its stations:
//   - a playback snapshot, which it follows whether it shows or not.
//   - pasted text, only while Browse's search field has the focus, which lands in the field.
//   - Browse's own messages, which a view without a directory leaves.
func TestRadioUpdateRoutes(t *testing.T) {
	t.Parallel()

	st := designtest.RadioPlayback()
	s := newEmpty(t, time.Now)

	_, ok := s.Update(view.PlaybackMsg{State: &st})
	assert.True(t, ok)
	assert.True(t, s.streaming, "the view follows the snapshot")

	_, ok = s.Update(tea.PasteMsg{Content: "jazz"})
	assert.False(t, ok, "a view without Browse takes no paste")

	_, ok = s.Update(browse.AddedMsg{Err: nil, Name: "FIP"})
	assert.False(t, ok, "a view without a directory leaves Browse's messages")

	browsing, _, _ := browsingRadio(t)

	_, ok = browsing.Update(tea.PasteMsg{Content: "jazz"})
	assert.False(t, ok, "a paste lands nowhere while the field has no focus")

	_, _ = browsing.Key(keymap.Search, "")

	cmd, ok := browsing.Update(tea.PasteMsg{Content: "jazz\nfunk"})
	assert.True(t, ok)
	assert.NotNil(t, cmd, "the paste starts the pause before the search")
	panel := designtest.RadioPanel()
	assert.Contains(t, drawnRadio(t, panel.Width, panel.Height, &playback.State{}, browsing).Plain(), "jazz funk",
		"the field takes one line")

	_, ok = browsing.Update(browse.AddedMsg{Err: context.Canceled, Name: "FIP"})
	assert.True(t, ok, "Browse takes its own messages")
}
