// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// fakeRadioLister serves stations from memory.
type fakeRadioLister struct {
	// err fails every call when set.
	err error
	// stations are the stations it lists.
	stations []radioStation
}

// fakeRadioPlayer records the play and add commands it receives.
type fakeRadioPlayer struct {
	// err fails every call when set.
	err error
	// played records the items of each Play call.
	played [][]playback.Item
	// added records the items of each Add call.
	added [][]playback.Item
	// starts records the start of each Play call.
	starts []int
}

// errRadio is the failure the fakes report.
var errRadio = errors.New("radio fake failed")

// The fakes stand in for the store and the controller.
var (
	_ radioLister = (*fakeRadioLister)(nil)
	_ queuer      = (*fakeRadioPlayer)(nil)
)

// Stations returns the stations, or err.
//
// Returns:
//   - []radioStation: the stations.
//   - error: err.
func (f *fakeRadioLister) Stations(context.Context) ([]radioStation, error) {
	if f.err != nil {
		return nil, f.err
	}

	return f.stations, nil
}

// Play records the call.
//
// Parameters:
//   - items: the items, which are recorded.
//   - start: the start, which is recorded.
//
// Returns:
//   - error: err.
func (f *fakeRadioPlayer) Play(_ context.Context, items []playback.Item, start int) error {
	f.played = append(f.played, items)
	f.starts = append(f.starts, start)

	return f.err
}

// Add records the call.
//
// Parameters:
//   - items: the items, which are recorded.
//
// Returns:
//   - error: err.
func (f *fakeRadioPlayer) Add(_ context.Context, items []playback.Item) error {
	f.added = append(f.added, items)

	return f.err
}

// radioWith returns a Radio view over lister and player that has loaded the board's stations,
// with rows rows inside its panel.
//
// Parameters:
//   - t: the test.
//   - player: the controller stand-in.
//   - rows: the rows inside the panel.
//
// Returns:
//   - *radioState: the view.
func radioWith(t *testing.T, player queuer, rows int) *radioState {
	t.Helper()

	lister := &fakeRadioLister{stations: radioBoardStations(), err: nil}
	rs := newRadioState(lister, player, testRun(t), time.Now)

	rs.resize(rows)

	msg, ok := rs.load()().(radioStationsMsg)
	require.True(t, ok)
	rs.land(&msg)

	return rs
}

// radioPress sends one key to the Radio view.
//
// Parameters:
//   - rs: the view.
//   - key: the key as [tea.KeyPressMsg.String] spells it, a rune or a named key.
//
// Returns:
//   - tea.Cmd: the command the key starts.
//   - bool: whether the view handled the key.
func radioPress(rs *radioState, key string) (tea.Cmd, bool) {
	return rs.key(key)
}

// TestRadioLoad covers the stations arriving in the lister's order, a failure keeping none, and
// the count the title shows for each.
func TestRadioLoad(t *testing.T) {
	t.Parallel()

	rs := radioWith(t, &fakeRadioPlayer{}, 27)

	assert.Equal(t, radioBoardStations(), rs.stations)
	assert.Equal(t, "9 stations", radioStationCount(rs))

	failing := newRadioState(&fakeRadioLister{stations: nil, err: errRadio}, &fakeRadioPlayer{},
		testRun(t), time.Now)
	assert.Empty(t, radioStationCount(failing), "nothing is counted before the stations arrive")

	msg, ok := failing.load()().(radioStationsMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRadio)

	failing.land(&msg)
	assert.True(t, failing.loaded)
	assert.Empty(t, failing.stations)
	assert.Empty(t, radioStationCount(failing))

	failing.land(&radioStationsMsg{err: nil, stations: radioBoardStations()[:1]})
	assert.Equal(t, "1 station", radioStationCount(failing))
}

// TestRadioKeysMoveTheCursor covers the list keys moving the cursor within the stations and
// keeping it in view, paging by the rows the list shows.
func TestRadioKeysMoveTheCursor(t *testing.T) {
	t.Parallel()

	// tests lists a sequence of keys and where the cursor and the first visible row end up,
	// with four stations visible.
	tests := []struct {
		name   string
		keys   []string
		cursor int
		offset int
	}{
		{"down", []string{"down", "j"}, 2, 0},
		{"up stops at the top", []string{"down", "k", "up"}, 0, 0},
		{"bottom", []string{"G"}, 8, 5},
		{"end then top", []string{"end", "g"}, 0, 0},
		{"page down", []string{"pgdown"}, 4, 1},
		{"page up", []string{"G", "pgup", "home", "pgdown", "pgup"}, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rs := radioWith(t, &fakeRadioPlayer{}, table.HeaderRows+4)

			for _, key := range tt.keys {
				cmd, handled := radioPress(rs, key)
				assert.True(t, handled, key)
				assert.Nil(t, cmd, key)
			}

			assert.Equal(t, tt.cursor, rs.pos.Cursor)
			assert.Equal(t, tt.offset, rs.pos.Offset)
		})
	}
}

// TestRadioKeysPlayAndAdd covers enter replacing the queue with the station under the cursor
// and a appending it, both as radio items played from the stream URL that carry the station's
// codec and bitrate, and a controller failure coming back as an errMsg.
func TestRadioKeysPlayAndAdd(t *testing.T) {
	t.Parallel()

	player := &fakeRadioPlayer{}
	rs := radioWith(t, player, 27)

	_, _ = radioPress(rs, "down")

	cmd, handled := radioPress(rs, "enter")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, handled = radioPress(rs, "a")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	want := playback.Item{
		Source: sources.RadioKey, Ref: radioBoardStations()[1].url, Title: "Radio Paradise · Main Mix", Artist: "",
		Album: "", Format: playback.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900}, Year: 0,
		Duration: 0,
	}

	assert.Equal(t, [][]playback.Item{{want}}, player.played)
	assert.Equal(t, []int{0}, player.starts)
	assert.Equal(t, [][]playback.Item{{want}}, player.added)

	player.err = errRadio

	for _, key := range []string{"enter", "a"} {
		cmd, _ = radioPress(rs, key)

		failed, ok := cmd().(errMsg)
		require.True(t, ok, key)
		require.ErrorIs(t, failed.err, errRadio, key)
	}
}

// TestRadioKeysLeftToTheCaller covers enter and a doing nothing on an empty list, and the keys
// the list does not bind staying with the caller, which n, e, i and b, the keys of the dialogs
// and Browse that the model takes first, are too.
func TestRadioKeysLeftToTheCaller(t *testing.T) {
	t.Parallel()

	player := &fakeRadioPlayer{}
	empty := newRadioState(&fakeRadioLister{stations: nil, err: nil}, player, testRun(t), time.Now)
	empty.land(&radioStationsMsg{err: nil, stations: nil})

	for _, key := range []string{"enter", "a"} {
		cmd, handled := radioPress(empty, key)
		assert.True(t, handled, key)
		assert.Nil(t, cmd, key)
	}

	assert.Empty(t, player.played)

	for _, key := range []string{"/", "q", "space", "p", "shift+down"} {
		cmd, handled := radioPress(empty, key)
		assert.False(t, handled, key)
		assert.Nil(t, cmd, key)
	}

	for _, key := range []string{radioNewKey, radioEditKey, radioImportKey, radioBrowseKey} {
		cmd, handled := radioPress(empty, key)
		assert.False(t, handled, "the model takes %s first", key)
		assert.Nil(t, cmd, key)
	}
}

// TestRadioRefreshKey covers ctrl+r loading the stations again.
func TestRadioRefreshKey(t *testing.T) {
	t.Parallel()

	lister := &fakeRadioLister{stations: radioBoardStations()[:2], err: nil}
	rs := newRadioState(lister, &fakeRadioPlayer{}, testRun(t), time.Now)

	cmd, handled := radioPress(rs, keymap.Refresh)
	require.True(t, handled)
	require.NotNil(t, cmd)

	msg, ok := cmd().(radioStationsMsg)
	require.True(t, ok)
	rs.land(&msg)

	assert.Len(t, rs.stations, 2)
}

// TestRadioObserve covers the view noticing a radio station is current, which takes the NOW
// STREAMING block's rows from the list, and dating title changes: a new title or a new entry
// restarts the age, and the same title keeps it.
func TestRadioObserve(t *testing.T) {
	t.Parallel()

	clock := &radioClock{at: radioEpoch()}
	start := clock.at
	rs := newRadioState(&fakeRadioLister{stations: nil, err: nil}, &fakeRadioPlayer{}, testRun(t), clock.now)

	rs.resize(27)

	idle := playback.State{}
	rs.observe(&idle)
	assert.False(t, rs.streaming)
	assert.Equal(t, 25, rs.listRows(), "the list takes every row below its header")

	st := radioBoardPlayback()

	clock.at = start.Add(time.Minute)
	rs.observe(&st)
	assert.True(t, rs.streaming)
	assert.Equal(t, 20, rs.listRows(), "the NOW STREAMING block and the gap above it take five rows")
	assert.Equal(t, start.Add(time.Minute), rs.since, "a new title restarts the age")

	clock.at = start.Add(2 * time.Minute)
	rs.observe(&st)
	assert.Equal(t, start.Add(time.Minute), rs.since, "the same title keeps its age")
	assert.Equal(t, start.Add(2*time.Minute), rs.seen)

	st.Queue[0].ID, st.Current = 8, 8

	clock.at = start.Add(3 * time.Minute)
	rs.observe(&st)
	assert.Equal(t, start.Add(3*time.Minute), rs.since, "the same title on another entry restarts the age")

	st.Queue[0].Item = playback.Item{
		Source: sources.LocalKey, Ref: "/music/a.flac", Title: "A", Artist: "", Album: "", Year: 0, Duration: 0,
	}
	rs.observe(&st)
	assert.False(t, rs.streaming, "a local track is not a station")

	rs.resize(1)
	assert.Zero(t, rs.listRows(), "a panel too low for the header shows no rows")
}

// TestRadioObserveReloads covers the stations loading again when the current stream says
// something new about itself, so the details it filled in show, and not when the stream says
// nothing new, says nothing at all, or the view has not loaded the stations yet.
func TestRadioObserveReloads(t *testing.T) {
	t.Parallel()

	lister := &fakeRadioLister{stations: radioBoardStations(), err: nil}
	unloaded := newRadioState(lister, &fakeRadioPlayer{}, testRun(t), time.Now)
	st := radioScreenPlayback()

	assert.Nil(t, unloaded.observe(&st), "the stations load when the view opens")

	rs := radioWith(t, &fakeRadioPlayer{}, 27)
	quiet := radioBoardPlayback()
	assert.Nil(t, rs.observe(&quiet), "a stream that says nothing fills nothing")

	cmd := rs.observe(&st)
	require.NotNil(t, cmd, "the stream's report fills the station's details")

	msg, ok := cmd().(radioStationsMsg)
	require.True(t, ok)
	assert.Equal(t, radioBoardStations(), msg.stations)

	assert.Nil(t, rs.observe(&st), "the same report loads nothing")

	st.Stream.Description = "Chilled beats"
	assert.NotNil(t, rs.observe(&st), "a changed report loads the stations again")

	assert.Nil(t, rs.observe(&quiet), "a stream that stops saying anything fills nothing")
}
