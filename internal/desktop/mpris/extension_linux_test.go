// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"strconv"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// names maps each source's key to its name, as accounts.Names does.
type names map[string]string

// Name returns the name of the source with key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - string: the name, or "" for one it does not know.
func (n names) Name(key string) string {
	return n[key]
}

// TestExtension covers the extension's properties: the current entry's source by name, the
// version, the first three entries up next with their artists in the same order, and the anchor
// as microseconds.
func TestExtension(t *testing.T) {
	t.Parallel()

	st := song(playback.StatusPlaying, 0)

	for i := range 4 {
		n := strconv.Itoa(i + 1)
		st.Queue = append(st.Queue, queue.Entry{ID: uint64(10 + i), Item: queue.Item{
			Title: "Next " + n, Artist: "Artist " + n,
		}})
	}

	at := &anchor{
		at: time.UnixMicro(1_700_000_000_000_000), position: 90 * time.Second, entry: st.Current, seeks: 0,
		advancing: true,
	}

	assert.Equal(t, map[string]dbus.Variant{
		propSource:         dbus.MakeVariant("Local files"),
		propVersion:        dbus.MakeVariant(uint32(1)),
		propUpNextTitles:   dbus.MakeVariant([]string{"Next 1", "Next 2", "Next 3"}),
		propUpNextArtists:  dbus.MakeVariant([]string{"Artist 1", "Artist 2", "Artist 3"}),
		propAdvancing:      dbus.MakeVariant(true),
		propAnchorPosition: dbus.MakeVariant(int64(90_000_000)),
		propAnchorTime:     dbus.MakeVariant(int64(1_700_000_000_000_000)),
	}, extension(st, at, names{"local": "Local files"}))

	alone := song(playback.StatusPlaying, 0)
	empty := extension(alone, at, nil)
	assert.Equal(t, []string{}, empty[propUpNextTitles].Value(), "nothing up next")
	assert.Empty(t, empty[propSource].Value(), "no names, no source")
}

// TestAnchored covers where the extension puts the position: the anchor stands while the
// position is where it puts it, playing or paused, and moves on a new entry, a counted seek, a
// change between advancing and standing still, or a drift past 1.5 seconds.
func TestAnchored(t *testing.T) {
	t.Parallel()

	start := time.Unix(1_700_000_000, 0)
	playing := song(playback.StatusPlaying, time.Minute)
	first := anchored(nil, playing, start)

	assert.Equal(t, &anchor{at: start, position: time.Minute, entry: 7, seeks: 0, advancing: true}, first,
		"the first snapshot anchors")

	// tests lists the snapshot two seconds after the first, and whether it moves the anchor.
	tests := []struct {
		st    func() *playback.State
		name  string
		moves bool
	}{
		{name: "playing on", st: func() *playback.State { return song(playback.StatusPlaying, time.Minute+2*time.Second) }},
		{name: "a little late", st: func() *playback.State { return song(playback.StatusPlaying, time.Minute+time.Second) }},
		{name: "stalled", moves: true, st: func() *playback.State { return song(playback.StatusPlaying, time.Minute) }},
		{name: "paused", moves: true, st: func() *playback.State { return song(playback.StatusPaused, time.Minute+2*time.Second) }},
		{name: "seeked", moves: true, st: func() *playback.State {
			st := song(playback.StatusPlaying, time.Minute+2*time.Second)
			st.Seeks++

			return st
		}},
		{name: "new entry", moves: true, st: func() *playback.State {
			st := song(playback.StatusPlaying, time.Minute+2*time.Second)
			st.Current = 8

			return st
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			later := anchored(first, tt.st(), start.Add(2*time.Second))
			assert.Equal(t, tt.moves, later != first)
		})
	}

	paused := anchored(nil, song(playback.StatusPaused, time.Minute), start)
	assert.Same(t, paused, anchored(paused, song(playback.StatusPaused, time.Minute), start.Add(time.Hour)),
		"a paused position stands")
}

// TestFollowExtension covers what the extension tells clients. A seek moves its anchor, and
// PropertiesChanged on the extension has the anchor with the new position.
func TestFollowExtension(t *testing.T) {
	t.Parallel()

	playing := song(playback.StatusPlaying, 10*time.Second)
	f := startPlayer(t, playing)

	seeked := *playing
	seeked.Position, seeked.Seeks = 4*time.Minute, playing.Seeks+1
	f.push(&seeked)

	changed := f.extensionSignal(t)
	assert.Equal(t, int64(240_000_000), changed[propAnchorPosition].Value())
	assert.Contains(t, changed, propAnchorTime)
}
