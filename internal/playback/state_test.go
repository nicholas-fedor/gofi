// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestStrings covers the String methods of Status and Repeat, including unknown values.
func TestStrings(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "playing", StatusPlaying.String())
	assert.Equal(t, "paused", StatusPaused.String())
	assert.Equal(t, "stopped", StatusStopped.String())
	assert.Equal(t, "unknown", Status(9).String())
	assert.Equal(t, "all", queue.RepeatAll.String())
	assert.Equal(t, "one", queue.RepeatOne.String())
	assert.Equal(t, "off", queue.RepeatOff.String())
	assert.Equal(t, "unknown", queue.Repeat(9).String())
}

// TestCurrentItem covers the current entry's item as the queue holds it, which keeps a station's
// name in its title, and the zero Item while nothing is current.
func TestCurrentItem(t *testing.T) {
	t.Parallel()

	st := snapshot()

	item, ok := st.CurrentItem()
	assert.True(t, ok)
	assert.Equal(t, queue.Item{Title: "Station", Artist: ""}, item)

	item, ok = (&State{Queue: st.Queue}).CurrentItem()
	assert.False(t, ok)
	assert.Equal(t, queue.Item{}, item)
}

// TestNowPlaying covers the item a player shows.
//
// The title a live stream sends for what is on air shows as the title, with the station in the
// artist's place. The queue's item shows while the stream has sent none. The zero Item shows while
// nothing is current.
func TestNowPlaying(t *testing.T) {
	t.Parallel()

	st := snapshot()

	item, ok := st.NowPlaying()
	assert.True(t, ok)
	assert.Equal(t, queue.Item{Title: "On Air", Artist: "Station"}, item)

	st.StreamTitle = ""

	item, ok = st.NowPlaying()
	assert.True(t, ok)
	assert.Equal(t, queue.Item{Title: "Station", Artist: ""}, item)

	_, ok = (&State{Queue: st.Queue}).NowPlaying()
	assert.False(t, ok)
}

// TestCover covers the cover the current entry shows. That is the art its stream names, its album's
// cover otherwise, and none while nothing is current.
func TestCover(t *testing.T) {
	t.Parallel()

	st := State{Current: 1, Queue: []queue.Entry{{ID: 1, Item: queue.Item{Source: "radio", AlbumRef: "album"}}}}

	key, ref := st.Cover()
	assert.Equal(t, "radio", key)
	assert.Equal(t, "album", ref, "the album's cover while the stream names no art")

	st.StreamArt = "https://x.example/art.jpg"

	key, ref = st.Cover()
	assert.Equal(t, "radio", key)
	assert.Equal(t, "https://x.example/art.jpg", ref, "the stream's art wins")

	key, ref = (&State{Queue: st.Queue}).Cover()
	assert.Empty(t, key)
	assert.Empty(t, ref)
}

// TestUpNext covers the entries after the current one, and the whole queue while nothing is
// current.
func TestUpNext(t *testing.T) {
	t.Parallel()

	st := snapshot()

	assert.Equal(t, st.Queue[2:], st.UpNext())
	assert.Equal(t, st.Queue, (&State{Queue: st.Queue}).UpNext())

	st.Current = 3
	assert.Empty(t, st.UpNext())
}

// TestNext covers the item after the current one, and none after the last entry. It also covers
// none while nothing is current, even though the whole queue is up next then.
func TestNext(t *testing.T) {
	t.Parallel()

	st := snapshot()

	item, ok := st.Next()
	assert.True(t, ok)
	assert.Equal(t, "Three", item.Title)

	st.Current = 3

	_, ok = st.Next()
	assert.False(t, ok)

	_, ok = (&State{Queue: st.Queue}).Next()
	assert.False(t, ok)
}

// TestNextRepeat covers the repeat cycle off, all, one, and back to off, with unknown modes falling
// back to off.
func TestNextRepeat(t *testing.T) {
	t.Parallel()

	assert.Equal(t, queue.RepeatAll, NextRepeat(queue.RepeatOff))
	assert.Equal(t, queue.RepeatOne, NextRepeat(queue.RepeatAll))
	assert.Equal(t, queue.RepeatOff, NextRepeat(queue.RepeatOne))
	assert.Equal(t, queue.RepeatOff, NextRepeat(queue.Repeat(9)))
}

// TestSeekTarget covers a relative seek moving by its step and stopping at the start.
func TestSeekTarget(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 15*time.Second, SeekTarget(10*time.Second, 5*time.Second))
	assert.Equal(t, 5*time.Second, SeekTarget(10*time.Second, -5*time.Second))
	assert.Zero(t, SeekTarget(3*time.Second, -5*time.Second), "a seek back stops at the start")
}

// TestVolumeTarget covers a relative volume change moving by its step and staying from 0 to 1.
func TestVolumeTarget(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 0.55, VolumeTarget(0.5, 0.05), 1e-12)
	assert.InDelta(t, 0.45, VolumeTarget(0.5, -0.05), 1e-12)
	assert.InDelta(t, 1, VolumeTarget(0.98, 0.05), 0, "the volume stops at full")
	assert.InDelta(t, 0, VolumeTarget(0.02, -0.05), 0, "the volume stops at silence")
}

// TestOutputVolume covers the gain the output plays at. That is the cube of the volume, which puts
// half volume about 18 dB below full, or silence while muted.
func TestOutputVolume(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// name names the case.
		name string
		// volume is the level the user set.
		volume float64
		// want is the gain.
		want float64
		// muted reports whether the output is muted.
		muted bool
	}{
		{name: "full", volume: 1, want: 1, muted: false},
		{name: "half", volume: 0.5, want: 0.125, muted: false},
		{name: "a tenth", volume: 0.1, want: 0.001, muted: false},
		{name: "silent", volume: 0, want: 0, muted: false},
		{name: "muted", volume: 0.5, want: 0, muted: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := State{Volume: tt.volume, Muted: tt.muted}
			assert.InDelta(t, tt.want, st.OutputVolume(), 1e-12)
		})
	}
}

// TestDescribe covers the trouble each failure is.
//
// The failures the user causes or sees, and those a closing controller leaves, are TroubleNone. The
// audio device's failure and a missing ffmpeg's each have their own. Any other failure is
// TroubleOther, with the first entry that would not play when the failure has one.
func TestDescribe(t *testing.T) {
	t.Parallel()

	refused := errors.New("refused")
	first := &queue.PlayError{Err: refused, Op: "open", Title: "Dead Air", ID: 3}

	// tests lists each failure with its trouble and the entry it names.
	tests := []struct {
		// name names the case.
		name string
		// err is the failure.
		err error
		// entry is the entry that would not play, or nil.
		entry *queue.PlayError
		// want is the trouble.
		want Trouble
	}{
		{name: "no failure", err: nil, entry: nil, want: TroubleNone},
		{name: "nothing playing", err: fmt.Errorf("seek: %w", queue.ErrNothingPlaying), entry: nil, want: TroubleNone},
		{name: "not seekable", err: fmt.Errorf("seek: %w", audio.ErrNotSeekable), entry: nil, want: TroubleNone},
		{name: "not current", err: fmt.Errorf("seek: %w", engine.ErrNotCurrent), entry: nil, want: TroubleNone},
		{name: "entry gone", err: fmt.Errorf("remove: %w", ErrNotFound), entry: nil, want: TroubleNone},
		{name: "closed", err: fmt.Errorf("play: %w", ErrClosed), entry: nil, want: TroubleNone},
		{name: "canceled", err: fmt.Errorf("play: %w", context.Canceled), entry: nil, want: TroubleNone},
		{name: "device", err: fmt.Errorf("output: %w: busy", output.ErrDevice), entry: nil, want: TroubleDevice},
		{name: "ffmpeg", err: fmt.Errorf("play: %w", decode.ErrNeedsFFmpeg), entry: nil, want: TroubleFFmpeg},
		{name: "anything else", err: refused, entry: nil, want: TroubleOther},
		{
			name:  "entries that would not play",
			err:   errors.Join(first, &queue.PlayError{Err: refused, Op: "open", Title: "Groove Salad", ID: 4}),
			entry: first, want: TroubleOther,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			trouble, entry := Describe(tt.err)

			assert.Equal(t, tt.want, trouble)
			assert.Same(t, tt.entry, entry)
		})
	}
}

// snapshot returns a state of three entries, the second of them current, whose live stream has a
// title on air.
func snapshot() State {
	return State{
		Queue: []queue.Entry{
			{Item: queue.Item{Title: "One", Artist: "A"}, ID: 1},
			{Item: queue.Item{Title: "Station", Artist: ""}, ID: 2},
			{Item: queue.Item{Title: "Three", Artist: "C"}, ID: 3},
		},
		Current:     2,
		StreamTitle: "On Air",
	}
}
