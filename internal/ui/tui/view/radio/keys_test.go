// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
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
				cmd, handled := s.Key(key)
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

	_, _ = s.Key("down")

	cmd, handled := s.Key("enter")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	cmd, handled = s.Key("a")
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	want := playback.Item{
		Source: source.RadioKey, Ref: boardStations()[1].URL, Title: "Radio Paradise · Main Mix", Artist: "",
		Album: "", Format: media.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900}, Year: 0,
		Duration: 0,
	}

	assert.Equal(t, [][]playback.Item{{want}}, player.played)
	assert.Equal(t, []int{0}, player.starts)
	assert.Equal(t, [][]playback.Item{{want}}, player.added)

	player.err = errRadio

	for _, key := range []string{"enter", "a"} {
		cmd, _ = s.Key(key)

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
	log := zerolog.Nop()
	empty := newWith(t, &fakeLister{stations: nil, err: nil}, player, time.Now, &log)
	empty.land(&stationsMsg{err: nil, stations: nil})

	for _, key := range []string{"enter", "a", EditStationKey} {
		cmd, handled := empty.Key(key)
		assert.True(t, handled, key)
		assert.Nil(t, cmd, key)
	}

	assert.Empty(t, player.played)

	for _, key := range []string{"/", "q", "space", "p", "shift+down"} {
		cmd, handled := empty.Key(key)
		assert.False(t, handled, key)
		assert.Nil(t, cmd, key)
	}
}

// TestRadioAskKeys covers the keys that ask the caller to open something:
//   - n asks for the Add station dialog.
//   - e asks for the Edit station dialog of the station under the cursor.
//   - i asks for the Import M3U/PLS dialog, with the stations listed.
//   - b asks for Browse.
func TestRadioAskKeys(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)
	_, _ = s.Key(keymap.Down)

	// tests lists each key and the message it asks with.
	tests := []struct {
		want tea.Msg
		key  string
	}{
		{AddStationAskMsg{}, AddStationKey},
		{EditStationAskMsg{Station: boardStations()[1]}, EditStationKey},
		{ImportAskMsg{Stations: boardStations()}, ImportKey},
		{BrowseAskMsg{}, BrowseKey},
	}

	for _, tt := range tests {
		cmd, handled := s.Key(tt.key)
		require.True(t, handled, tt.key)
		require.NotNil(t, cmd, tt.key)
		assert.Equal(t, tt.want, cmd(), tt.key)
	}
}

// TestRadioRefreshKey covers ctrl+r loading the stations again.
func TestRadioRefreshKey(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	s := newWith(t, &fakeLister{stations: boardStations()[:2], err: nil}, &fakePlayer{}, time.Now, &log)

	cmd, handled := s.Key(keymap.Refresh)
	require.True(t, handled)
	loaded(t, s, cmd)

	assert.Len(t, s.stations, 2)
}
