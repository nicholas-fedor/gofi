// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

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

			s := radioWith(t, &fakePlayer{}, table.HeaderRows+4)

			for _, key := range tt.keys {
				cmd, handled := s.Key(key, "")
				assert.True(t, handled, key)
				assert.Nil(t, cmd, key)
			}

			assert.Equal(t, tt.cursor, s.pos.Cursor)
			assert.Equal(t, tt.offset, s.pos.Offset)
		})
	}
}

// TestRadioKeysPlayAndAdd covers enter replacing the queue with the station under the cursor
// and a appending it. Both send radio items played from the stream URL, which carry the
// station's codec and bitrate. A controller failure comes back through the call.
func TestRadioKeysPlayAndAdd(t *testing.T) {
	t.Parallel()

	player := &fakePlayer{}
	s := radioWith(t, player, 27)

	_, _ = s.Key("down", "")

	cmd, handled := s.Key("enter", "")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, handled = s.Key("a", "")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	want := queue.Item{
		Source: source.RadioKey, Ref: boardStations()[1].URL, Title: "Radio Paradise · Main Mix", Artist: "",
		Album: "", Format: audio.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900}, Year: 0,
		Duration: 0,
	}

	assert.Equal(t, [][]queue.Item{{want}}, player.played)
	assert.Equal(t, []int{0}, player.starts)
	assert.Equal(t, [][]queue.Item{{want}}, player.added)

	player.err = errRadio

	for _, key := range []string{"enter", "a"} {
		cmd, _ = s.Key(key, "")

		failed, ok := cmd().(failMsg)
		require.True(t, ok, key)
		require.ErrorIs(t, failed.err, errRadio, key)
	}
}

// TestRadioKeysLeftToTheCaller covers enter, a and e doing nothing on an empty list, and the keys
// the list does not bind staying with the caller.
func TestRadioKeysLeftToTheCaller(t *testing.T) {
	t.Parallel()

	player := &fakePlayer{}
	empty := newWith(t, &fakeLister{stations: nil, err: nil}, player, time.Now)
	empty.land(&stationsMsg{err: nil, stations: nil})

	for _, key := range []string{"enter", "a", keymap.Edit} {
		cmd, handled := empty.Key(key, "")
		assert.True(t, handled, key)
		assert.Nil(t, cmd, key)
	}

	assert.Empty(t, player.played)

	for _, key := range []string{"/", "q", "space", "p", "shift+down"} {
		cmd, handled := empty.Key(key, "")
		assert.False(t, handled, key)
		assert.Nil(t, cmd, key)
	}
}

// TestRadioAskKeys covers the keys that ask the caller to open something:
//   - n asks for the Add station dialog.
//   - e asks for the Edit station dialog of the station under the cursor.
//   - i asks for the Import M3U/PLS dialog, with the stations listed.
//
// Without a directory, b opens nothing, and the view still takes it.
func TestRadioAskKeys(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)
	_, _ = s.Key(keymap.Down, "")

	// tests lists each key and the message it asks with.
	tests := []struct {
		want tea.Msg
		key  string
	}{
		{panel.AddStationMsg{}, keymap.New},
		{panel.EditStationMsg{
			Name: boardStations()[1].Name, URL: boardStations()[1].URL, Genre: boardStations()[1].Genre,
			Country: boardStations()[1].Country,
		}, keymap.Edit},
		{panel.ImportStationsMsg{Known: knownStations()}, keymap.Import},
	}

	for _, tt := range tests {
		cmd, handled := s.Key(tt.key, "")
		require.True(t, handled, tt.key)
		require.NotNil(t, cmd, tt.key)
		assert.Equal(t, tt.want, cmd(), tt.key)
	}

	cmd, handled := s.Key(keymap.Browse, "")
	assert.True(t, handled)
	assert.Nil(t, cmd, "no Browse opens without a directory")
	assert.False(t, s.Browsing())
}

// TestRadioRefreshKey covers ctrl+r loading the stations again.
func TestRadioRefreshKey(t *testing.T) {
	t.Parallel()

	s := newWith(t, &fakeLister{stations: boardStations()[:2], err: nil}, &fakePlayer{}, time.Now)

	cmd, handled := s.Key(keymap.Refresh, "")
	require.True(t, handled)
	loaded(t, s, cmd)

	assert.Len(t, s.stations, 2)
}

// TestRadioBrowseKeys covers the keys while Browse shows:
//   - / puts the focus in its search field, which takes every key but ctrl+c.
//   - esc gives the focus back, and ctrl+o opens the sort picker, whose menu takes every key.
//   - esc closes the menu, an unbound key is left to the caller, and esc goes back to the list.
func TestRadioBrowseKeys(t *testing.T) {
	t.Parallel()

	s, _, _ := browsingRadio(t)

	_, ok := s.Key(keymap.Search, "")
	require.True(t, ok)
	require.True(t, s.Typing())

	_, ok = s.Key("n", "n")
	assert.True(t, ok, "the field takes the view's keys")

	_, ok = s.Key(keymap.Quit, "")
	assert.False(t, ok, "ctrl+c is left to the caller")

	_, ok = s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.False(t, s.Typing())

	cmd, ok := s.Key(keymap.SortMenu, "")
	require.True(t, ok)
	settleView(t, s, cmd)
	require.True(t, s.Menu())

	_, ok = s.Key(keymap.Down, "")
	assert.True(t, ok, "the menu takes the list keys")

	_, ok = s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.False(t, s.Menu())

	_, ok = s.Key("x", "x")
	assert.False(t, ok, "Browse leaves the keys it does not bind")

	_, ok = s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.False(t, s.Browsing(), "esc goes back to the list")

	_, ok = s.Key(keymap.Down, "")
	assert.True(t, ok)
	assert.Equal(t, 1, s.pos.Cursor, "the list takes its keys again")
}

// knownStations returns the board's stations by name and stream address, as an import knows them.
//
// Returns:
//   - []stations.Entry: the stations.
func knownStations() []stations.Entry {
	listed := boardStations()
	known := make([]stations.Entry, 0, len(listed))

	for i := range listed {
		known = append(known, stations.Entry{Name: listed[i].Name, URL: listed[i].URL})
	}

	return known
}

// TestRadioBrowseAdd covers a of Browse adding the station under its cursor, which asks for the
// toast that names it.
func TestRadioBrowseAdd(t *testing.T) {
	t.Parallel()

	s, _, editor := browsingRadio(t)

	cmd, ok := s.Key(keymap.Add, "")
	require.True(t, ok)
	assert.Contains(t, settleView(t, s, cmd), tea.Msg(panel.ToastMsg{
		Err: nil, Title: "Added to stations", Body: radio.BrowseStations()[0].Name, Kind: toast.Info,
	}))
	assert.Len(t, editor.Added, 1)
}
