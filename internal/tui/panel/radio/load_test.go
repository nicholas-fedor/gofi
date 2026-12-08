// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// failedEntry is the queue entry of a station that would not play.
const failedEntry = 900

// errUnreachable is the error of a station that does not answer.
var errUnreachable = errors.New("404 Not Found")

// TestRadioLoad covers the stations arriving in the order the lister gives them and a failure
// keeping none. It also covers the count the title shows for each.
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

// TestRadioLandKeepsCursor covers the cursor staying on its station when the stations arrive in a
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
		cmd, ok := s.Update(ask.ChangedMsg{Kind: kind})
		assert.True(t, ok, "%v", kind)

		_, ok = cmd().(stationsMsg)
		assert.True(t, ok, "%v lists the stations again", kind)
	}

	_, ok := s.Update(ask.ChangedMsg{Kind: changes.KindHistory})
	assert.False(t, ok, "the plays leave the stations as they are")
}

// TestRadioUpdateRoutes covers the messages the view takes besides its stations:
//   - a playback snapshot, which it follows whether it shows or not.
//   - pasted text, which goes into Browse's search field and only while the field has the focus.
//   - Browse's own messages, which a view without a directory leaves.
func TestRadioUpdateRoutes(t *testing.T) {
	t.Parallel()

	st := radio.Playback()
	s := newEmpty(t, time.Now)
	browsing, _, _ := browsingRadio(t)

	add, ok := browsing.Key(keymap.Add, "")
	require.True(t, ok)
	require.NotNil(t, add)

	added := add()
	require.Equal(t, "browse.addedMsg", fmt.Sprintf("%T", added), "the add delivers Browse's own message")

	_, ok = s.Update(view.PlaybackMsg{State: &st})
	assert.True(t, ok)
	assert.True(t, s.streaming, "the view follows the snapshot")

	_, ok = s.Update(tea.PasteMsg{Content: "jazz"})
	assert.False(t, ok, "a view without Browse takes no paste")

	_, ok = s.Update(added)
	assert.False(t, ok, "a view without a directory leaves Browse's messages")

	_, ok = browsing.Update(tea.PasteMsg{Content: "jazz"})
	assert.False(t, ok, "a paste lands nowhere while the field has no focus")

	_, _ = browsing.Key(keymap.Search, "")

	cmd, ok := browsing.Update(tea.PasteMsg{Content: "jazz\nfunk"})
	assert.True(t, ok)
	assert.NotNil(t, cmd, "the paste starts the pause before the search")
	area := radio.Panel()
	assert.Contains(t, drawnRadio(t, area.Width, area.Height, &playback.State{}, browsing).Plain(), "jazz funk",
		"the field takes one line")

	_, ok = browsing.Update(added)
	assert.True(t, ok, "Browse takes its own messages")
}

// TestRadioActions covers playing a station in place of the queue, from its start, and adding
// one to the queue. Each one's error is wrapped with what failed.
func TestRadioActions(t *testing.T) {
	t.Parallel()

	player := &fakePlayer{}
	first := boardStations()[0]
	item := stations.Item(first.Name, first.URL, first.Codec, "", first.Kbps)

	require.NoError(t, play(t.Context(), player, &item))
	require.NoError(t, enqueue(t.Context(), player, &item))
	assert.Equal(t, [][]queue.Item{{item}}, player.played)
	assert.Equal(t, []int{0}, player.starts)
	assert.Equal(t, [][]queue.Item{{item}}, player.added)

	player.err = errRadio

	err := play(t.Context(), player, &item)
	require.ErrorIs(t, err, errRadio)
	assert.Contains(t, err.Error(), "play station")

	err = enqueue(t.Context(), player, &item)
	require.ErrorIs(t, err, errRadio)
	assert.Contains(t, err.Error(), "add station")
}

// failedPlayback returns a snapshot whose error names a station that failed to open, queued
// after the snapshot's own entries.
//
// Parameters:
//   - st: the snapshot it builds on.
//   - name: the station's name.
//   - stream: the station's stream address.
//
// Returns:
//   - playback.State: the snapshot.
func failedPlayback(st *playback.State, name, stream string) playback.State {
	failed := *st
	entry := queue.Entry{Item: stations.Item(name, stream, "", "", 0), ID: failedEntry}
	failed.Queue = append(slices.Clone(st.Queue), entry)
	failed.Err = &queue.PlayError{Err: errUnreachable, Op: "open", Title: name, ID: entry.ID}

	return failed
}

// TestRadioNoteFailures covers the stations the view marks. A station that fails is still marked
// while it opens again and while it redials, and is unmarked once it is heard. The marks the view
// gives out are a copy of its own.
func TestRadioNoteFailures(t *testing.T) {
	t.Parallel()

	st := radio.Playback()
	s := boardView(t, &st)

	base := radio.Playback()
	failed := failedPlayback(&base, "SomaFM · Groove Salad", radio.RadioStream)
	s.observe(&failed)
	assert.Equal(t, map[string]bool{radio.RadioStream: true}, s.failedStreams())

	marks := s.failedStreams()
	clear(marks)
	assert.Len(t, s.failedStreams(), 1, "the view keeps its own marks")

	for name, change := range map[string]func(*playback.State){
		"opening":   func(again *playback.State) { again.Loading = true },
		"redialing": func(again *playback.State) { again.Reconnecting = true },
		"paused":    func(again *playback.State) { again.Status = playback.StatusPaused },
	} {
		again := radio.Playback()
		change(&again)
		s.observe(&again)
		assert.Len(t, s.failedStreams(), 1, name)
	}

	s.observe(&st)
	assert.Empty(t, s.failedStreams(), "a station heard is no longer marked")
}

// TestDrawRadioFailedStation covers a listed station that would not play: the failed mark in
// the error color, and the rest of its row dimmed.
func TestDrawRadioFailedStation(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := radio.Playback()
	s := boardView(t, &st)
	station := s.stations[1]

	failed := failedPlayback(&st, station.Name, station.URL)
	s.observe(&failed)
	s.observe(&st)

	area := radio.Panel()
	cv := drawnRadio(t, area.Width, area.Height, &st, s)
	plain := strings.Split(cv.Plain(), "\n")
	rows := strings.Split(cv.Render(), "\n")

	assert.True(t, strings.HasPrefix(plain[4], "│"+style.GlyphFailed+" "+station.Name), plain[4])

	dim := designtest.StyleCode(t, pal.Style(theme.TextDim, theme.Background, false))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Error, theme.Background, false)),
		designtest.StyleAt(t, rows[4], style.GlyphFailed))
	assert.Equal(t, dim, designtest.StyleAt(t, rows[4], station.Name))
	assert.Equal(t, dim, designtest.StyleAt(t, rows[4], station.Genre))
}
