// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"math"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestRootProps covers the fixed root properties of a player without a window, a track list, or
// URIs to open.
func TestRootProps(t *testing.T) {
	t.Parallel()

	props := rootProps(nil)

	assert.Equal(t, "gofi", props["Identity"].Value())
	assert.Equal(t, false, props["CanQuit"].Value())
	assert.Equal(t, false, props["CanRaise"].Value())
	assert.Equal(t, false, props["HasTrackList"].Value())
	assert.Equal(t, []string{}, props["SupportedUriSchemes"].Value())
	assert.Equal(t, []string{}, props["SupportedMimeTypes"].Value())
}

// TestPlayerProps covers the player properties of a snapshot. That includes what each Can
// property makes of the queue around the current entry. An entry that opens reads the status
// it has once it opens.
func TestPlayerProps(t *testing.T) {
	t.Parallel()

	two := song(playback.StatusPlaying, 90*time.Second)
	two.Queue = append(two.Queue, queue.Entry{ID: 8, Item: two.Queue[0].Item})

	last := song(playback.StatusPaused, 0)
	repeating := song(playback.StatusPlaying, 0)
	repeating.Repeat = queue.RepeatAll

	radio := song(playback.StatusPlaying, time.Minute)
	radio.Duration = 0

	idle := song(playback.StatusStopped, 0)
	idle.Current = 0

	empty := song(playback.StatusStopped, 0)
	empty.Queue, empty.Current = nil, 0

	stopped := song(playback.StatusStopped, 0)

	opening := song(playback.StatusPlaying, 0)
	opening.Loading = true

	pausedOpening := song(playback.StatusPaused, 0)
	pausedOpening.Loading = true

	muted := song(playback.StatusPlaying, 0)
	muted.Volume, muted.Muted = 0.5, true

	// tests lists snapshots with the properties they give.
	tests := []struct {
		st   *playback.State
		want map[string]any
		name string
	}{
		{name: "next follows", st: two, want: map[string]any{
			"PlaybackStatus": "Playing", "CanGoNext": true, "CanGoPrevious": true, "CanPlay": true,
			"CanPause": true, "CanSeek": true, "Position": int64(90_000_000), "Volume": 0.5,
		}},
		{name: "last entry", st: last, want: map[string]any{
			"PlaybackStatus": "Paused", "CanGoNext": false, "CanSeek": true,
		}},
		{name: "repeating", st: repeating, want: map[string]any{"CanGoNext": true, "LoopStatus": "Playlist"}},
		{name: "live stream", st: radio, want: map[string]any{"CanSeek": false, "CanPause": true}},
		{name: "nothing current", st: idle, want: map[string]any{
			"PlaybackStatus": "Stopped", "CanGoNext": true, "CanGoPrevious": false, "CanPlay": true,
			"CanPause": false, "CanSeek": false,
		}},
		{name: "empty queue", st: empty, want: map[string]any{
			"CanGoNext": false, "CanPlay": false, "CanPause": false,
		}},
		{name: "stopped", st: stopped, want: map[string]any{"CanSeek": false, "CanPause": true}},
		{name: "opening", st: opening, want: map[string]any{"PlaybackStatus": "Playing", "CanPause": true}},
		{name: "opening paused", st: pausedOpening, want: map[string]any{"PlaybackStatus": "Paused"}},
		{name: "muted", st: muted, want: map[string]any{"Volume": 0.0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			props := playerProps(tt.st)
			for name, want := range tt.want {
				assert.Equal(t, want, props[name].Value(), name)
			}

			for _, rate := range []string{"Rate", "MinimumRate", "MaximumRate"} {
				value, ok := props[rate].Value().(float64)
				require.True(t, ok, rate)
				assert.InDelta(t, 1.0, value, 0, rate)
			}
			assert.Equal(t, true, props["CanControl"].Value())
			assert.Equal(t, tt.st.Shuffle, props["Shuffle"].Value())
		})
	}
}

// TestMetadata covers the metadata of the current entry:
//   - a local file has its file URL, and a remote track has none.
//   - a live stream shows its title with the station as the artist.
//   - the length falls back to the item's.
func TestMetadata(t *testing.T) {
	t.Parallel()

	remote := song(playback.StatusPlaying, 0)
	remote.Queue[0].Item.Source, remote.Queue[0].Item.Ref = "navidrome", "track-1"
	remote.Duration, remote.Queue[0].Item.Duration = 0, 3*time.Minute

	radio := song(playback.StatusPlaying, 0)
	radio.Queue[0].Item = queue.Item{
		Source: "radio", Ref: "groove", Title: "Groove Salad", Artist: "", Album: "",
		Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Year: 0, Duration: 0,
	}
	radio.StreamTitle, radio.Duration = "Boards of Canada - Dayvan Cowboy", 0

	idle := song(playback.StatusStopped, 0)
	idle.Current = 0

	// tests lists snapshots with the metadata they give.
	tests := []struct {
		st   *playback.State
		want map[string]dbus.Variant
		name string
	}{
		{name: "local", st: song(playback.StatusPlaying, 0), want: map[string]dbus.Variant{
			"mpris:trackid":        dbus.MakeVariant(dbus.ObjectPath("/org/gofi/track/7")),
			"xesam:title":          dbus.MakeVariant("So What"),
			"xesam:artist":         dbus.MakeVariant([]string{"Miles Davis"}),
			"xesam:album":          dbus.MakeVariant("Kind of Blue"),
			"xesam:contentCreated": dbus.MakeVariant("1959"),
			"mpris:length":         dbus.MakeVariant(int64(540_000_000)),
			"xesam:url":            dbus.MakeVariant("file:///music/So%20What.flac"),
		}},
		{name: "remote", st: remote, want: map[string]dbus.Variant{
			"mpris:trackid":        dbus.MakeVariant(dbus.ObjectPath("/org/gofi/track/7")),
			"xesam:title":          dbus.MakeVariant("So What"),
			"xesam:artist":         dbus.MakeVariant([]string{"Miles Davis"}),
			"xesam:album":          dbus.MakeVariant("Kind of Blue"),
			"xesam:contentCreated": dbus.MakeVariant("1959"),
			"mpris:length":         dbus.MakeVariant(int64(180_000_000)),
		}},
		{name: "radio", st: radio, want: map[string]dbus.Variant{
			"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/org/gofi/track/7")),
			"xesam:title":   dbus.MakeVariant("Boards of Canada - Dayvan Cowboy"),
			"xesam:artist":  dbus.MakeVariant([]string{"Groove Salad"}),
		}},
		{name: "nothing current", st: idle, want: map[string]dbus.Variant{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, metadata(tt.st))
		})
	}
}

// TestFileURL covers only local items with an absolute path getting a file URL.
func TestFileURL(t *testing.T) {
	t.Parallel()

	item := song(playback.StatusPlaying, 0).Queue[0].Item

	link, ok := fileURL(&item)
	require.True(t, ok)
	assert.Equal(t, "file:///music/So%20What.flac", link)

	item.Ref = "relative.flac"
	_, ok = fileURL(&item)
	assert.False(t, ok)

	item.Source, item.Ref = "jellyfin", "/music/So What.flac"
	_, ok = fileURL(&item)
	assert.False(t, ok)
}

// TestChanges covers the diff of two property sets, which never reports the position.
func TestChanges(t *testing.T) {
	t.Parallel()

	before := playerProps(song(playback.StatusPlaying, 0))

	assert.Empty(t, changes(before, before))

	after := playerProps(song(playback.StatusPaused, time.Minute))
	assert.Equal(t, map[string]dbus.Variant{"PlaybackStatus": dbus.MakeVariant("Paused")}, changes(before, after))

	moved := song(playback.StatusPlaying, 0)
	moved.Queue[0].Item.Title = "Freddie Freeloader"
	changed := changes(before, playerProps(moved))
	require.Contains(t, changed, "Metadata")
	assert.Len(t, changed, 1)

	assert.Len(t, changes(map[string]dbus.Variant{}, before), len(before)-1, "every property but the position")
}

// TestSeeked covers telling a seek from playing by the controller's count of seeks.
//
// A counted move on the same entry is a seek, even while paused. Playing on, a stall that holds the
// position, a new entry, a stop, and an entry still opening are not.
func TestSeeked(t *testing.T) {
	t.Parallel()

	// moved returns a snapshot at pos with one more seek counted than song gives.
	moved := func(status playback.Status, pos time.Duration) *playback.State {
		st := song(status, pos)
		st.Seeks++

		return st
	}

	other := moved(playback.StatusPlaying, 0)
	other.Current = 8

	opening := song(playback.StatusPlaying, 0)
	opening.Loading = true

	// tests lists snapshot pairs.
	tests := []struct {
		before *playback.State
		after  *playback.State
		name   string
		want   bool
	}{
		{
			name: "playing on", before: song(playback.StatusPlaying, time.Minute),
			after: song(playback.StatusPlaying, 61*time.Second),
		},
		{
			name: "stalled", before: song(playback.StatusPlaying, time.Minute),
			after: song(playback.StatusPlaying, time.Minute),
		},
		{
			name: "forward", before: song(playback.StatusPlaying, time.Minute),
			after: moved(playback.StatusPlaying, 2*time.Minute), want: true,
		},
		{
			name: "restart", before: song(playback.StatusPlaying, time.Minute),
			after: moved(playback.StatusPlaying, 0), want: true,
		},
		{
			name: "while paused", before: song(playback.StatusPaused, time.Minute),
			after: moved(playback.StatusPaused, 3*time.Minute), want: true,
		},
		{name: "new entry", before: song(playback.StatusPlaying, time.Minute), after: other},
		{
			name: "stopped", before: song(playback.StatusPlaying, time.Minute),
			after: moved(playback.StatusStopped, 0),
		},
		{name: "opening", before: opening, after: opening},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, seeked(tt.before, tt.after))
		})
	}
}

// TestFromMicros covers converting client microseconds, which saturate rather than overflow.
func TestFromMicros(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 1500*time.Millisecond, fromMicros(1_500_000))
	assert.Equal(t, -time.Second, fromMicros(-1_000_000))
	assert.Positive(t, fromMicros(math.MaxInt64))
	assert.Negative(t, fromMicros(math.MinInt64))
}

// TestLoopStatus covers the loop statuses, each of which round-trips with its repeat mode.
func TestLoopStatus(t *testing.T) {
	t.Parallel()

	for _, mode := range []queue.Repeat{queue.RepeatOff, queue.RepeatAll, queue.RepeatOne} {
		got, ok := repeatMode(loopName(mode))
		require.True(t, ok)
		assert.Equal(t, mode, got)
	}

	assert.Equal(t, "None", loopName(queue.Repeat(99)))

	_, ok := repeatMode("Sometimes")
	assert.False(t, ok)

	_, ok = repeatMode(2)
	assert.False(t, ok, "a loop status is a string")
}

// TestStatusName covers the playback statuses, with Stopped for an unknown one.
func TestStatusName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Playing", statusName(playback.StatusPlaying))
	assert.Equal(t, "Paused", statusName(playback.StatusPaused))
	assert.Equal(t, "Stopped", statusName(playback.StatusStopped))
	assert.Equal(t, "Stopped", statusName(playback.Status(99)))
}
