// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// errUnreachable stands in for a station that does not answer.
var errUnreachable = errors.New("404 Not Found")

// TestIsStation covers a station's item, which is a station, and a track, which is not.
func TestIsStation(t *testing.T) {
	t.Parallel()

	station := Item("FIP", "https://fip.example/stream", "", 0)
	track := queue.Item{Source: source.LocalKey, Ref: "/m/a.flac"}

	assert.True(t, IsStation(&station))
	assert.False(t, IsStation(&track))
}

// TestPlaysStream covers a queue item playing a station from its stream address, and the zero
// item, which plays none.
func TestPlaysStream(t *testing.T) {
	t.Parallel()

	item := Item("FIP", "https://fip.example/stream", "", 0)

	assert.True(t, PlaysStream(&item, "https://fip.example/stream"))
	assert.False(t, PlaysStream(&item, "https://nts.example/stream"))

	var none queue.Item

	assert.False(t, PlaysStream(&none, ""), "the zero item plays no station")
}

// TestPlaysNamed covers a queue item playing a station by its name, as a favorite or a play
// names it, and an item of another source with the same title, which plays no station.
func TestPlaysNamed(t *testing.T) {
	t.Parallel()

	item := Item("FIP", "https://fip.example/stream", "", 0)
	track := queue.Item{Source: "local", Ref: "/m/fip.flac", Title: "FIP"}

	assert.True(t, PlaysNamed(&item, "FIP"))
	assert.False(t, PlaysNamed(&item, "NTS 1"))
	assert.False(t, PlaysNamed(&track, "FIP"), "a track titled as a station plays no station")
}

// TestFailed covers reading the stations out of a snapshot's error:
//   - a station alone.
//   - a track beside it.
//   - an entry that is not queued anymore.
//   - no error.
func TestFailed(t *testing.T) {
	t.Parallel()

	queued := queue.Entry{Item: Item("Talk Radio Europe", "https://example.com/tre", "", 0), ID: 900}
	angel := queue.Entry{
		Item: queue.Item{Track: catalog.Track{Source: "local", Ref: "a.flac", Title: "Angel"}}, ID: 901,
	}
	failure := &queue.PlayError{Err: errUnreachable, Op: "open", Title: "Talk Radio Europe", ID: queued.ID}

	station := playback.State{Queue: []queue.Entry{queued}, Err: failure}
	track := playback.State{
		Queue: []queue.Entry{queued, angel},
		Err:   errors.Join(failure, &queue.PlayError{Err: errUnreachable, Op: "open", Title: "Angel", ID: angel.ID}),
	}
	gone := playback.State{Queue: nil, Err: failure}
	none := playback.State{Queue: []queue.Entry{queued}, Err: nil}

	for name, tc := range map[string]struct {
		// st is the snapshot.
		st *playback.State
		// want are the failed stations' streams.
		want []string
		// alone is whether only stations failed.
		alone bool
	}{
		"station":  {st: &station, want: []string{"https://example.com/tre"}, alone: true},
		"tracks":   {st: &track, want: []string{"https://example.com/tre"}, alone: false},
		"unqueued": {st: &gone, want: []string{}, alone: false},
		"none":     {st: &none, want: []string{}, alone: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			streams, alone := Failed(tc.st)
			assert.Equal(t, tc.want, streams)
			assert.Equal(t, tc.alone, alone)
		})
	}
}

// TestCurrent covers the current station:
//   - a radio item current, as the queue holds it, with the station's name as its title.
//   - a track current, which is no station.
//   - nothing current.
func TestCurrent(t *testing.T) {
	t.Parallel()

	station := queue.Entry{Item: Item("SomaFM · Groove Salad", grooveURL, "MP3", 128), ID: 7}
	track := queue.Entry{Item: queue.Item{Track: catalog.Track{Source: source.LocalKey, Ref: "a.flac"}}, ID: 8}
	queued := []queue.Entry{station, track}

	for name, tc := range map[string]struct {
		// st is the playback state.
		st *playback.State
		// want is the station's item.
		want queue.Item
		// ok is whether a station is current.
		ok bool
	}{
		"station": {st: &playback.State{Queue: queued, Current: station.ID}, want: station.Item, ok: true},
		"track":   {st: &playback.State{Queue: queued, Current: track.ID}, want: queue.Item{}, ok: false},
		"nothing": {st: &playback.State{Queue: queued, Current: 0}, want: queue.Item{}, ok: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			item, ok := Current(tc.st)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, item)
		})
	}
}
