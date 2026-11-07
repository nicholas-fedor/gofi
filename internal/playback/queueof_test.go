// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// minSec builds a length from minutes and seconds.
func minSec(minutes, seconds int) time.Duration {
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
}

// detailTracks returns the eleven tracks of Mezzanine the album detail board lists, from the
// local files as 16-bit FLAC at 44.1 kHz.
func detailTracks() []catalog.Track {
	// rows lists the board's track titles and lengths, in album order.
	rows := []struct {
		title  string
		length time.Duration
	}{
		{"Angel", minSec(6, 18)},
		{"Risingson", minSec(4, 58)},
		{"Teardrop", minSec(5, 29)},
		{"Inertia Creeps", minSec(5, 56)},
		{"Exchange", minSec(4, 11)},
		{"Dissolved Girl", minSec(6, 5)},
		{"Man Next Door", minSec(5, 55)},
		{"Black Milk", minSec(6, 20)},
		{"Mezzanine", minSec(5, 54)},
		{"Group Four", minSec(8, 13)},
		{"(Exchange)", minSec(4, 12)},
	}

	tracks := make([]catalog.Track, 0, len(rows))
	for i, row := range rows {
		tracks = append(tracks, catalog.Track{
			Source: "local", Ref: fmt.Sprintf("mezzanine/%02d", i+1), Title: row.title, Artist: "Massive Attack",
			Album: "Mezzanine", Genre: "Trip hop", Format: audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100},
			Year: 1998, Disc: 1, Number: i + 1, Duration: row.length,
		})
	}

	return tracks
}

// TestQueueOf covers the queue items of the album detail board's tracks. The items keep the
// tracks' order, sources, refs and metadata, and each track's number. Every item carries the
// album's count of 11, with no disc on an album of one disc.
func TestQueueOf(t *testing.T) {
	t.Parallel()

	tracks := detailTracks()
	items := QueueOf(tracks)

	require.Len(t, items, len(tracks))

	for i := range tracks {
		want := ItemOf(tracks[i])
		want.TrackCount = len(tracks)

		assert.Equal(t, want, items[i])
	}

	assert.Equal(t, Item{
		Source: "local", Ref: "mezzanine/06", Title: "Dissolved Girl", Artist: "Massive Attack",
		Album: "Mezzanine", Format: audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100}, Year: 1998,
		Number: 6, TrackCount: 11, Duration: minSec(6, 5),
	}, items[5])
}

// TestQueueOfPlaces covers where the items of other albums sit:
//   - each disc of an album of several discs counts its own tracks and keeps its number, disc 1
//     and a track without a disc among them, as the album detail numbers them 1-2 and 2-1.
//   - a disc whose listing leaves out a track counts up to its highest number.
//   - a track with no number keeps the count without a number.
//   - an album without discs or numbers counts its tracks.
func TestQueueOfPlaces(t *testing.T) {
	t.Parallel()

	// place is where an item sits: its disc, number and count.
	type place struct {
		disc, number, count int
	}

	// tests lists each album's tracks, as disc and number pairs, and the places of their items.
	tests := []struct {
		name   string
		tracks [][2]int
		want   []place
	}{
		{
			name:   "two discs",
			tracks: [][2]int{{1, 1}, {1, 2}, {2, 1}, {2, 2}, {2, 3}},
			want:   []place{{1, 1, 2}, {1, 2, 2}, {2, 1, 3}, {2, 2, 3}, {2, 3, 3}},
		},
		{
			name:   "a first disc without its number",
			tracks: [][2]int{{0, 1}, {0, 2}, {2, 1}},
			want:   []place{{1, 1, 2}, {1, 2, 2}, {2, 1, 1}},
		},
		{
			name:   "a track left out",
			tracks: [][2]int{{1, 1}, {1, 2}, {1, 4}},
			want:   []place{{0, 1, 4}, {0, 2, 4}, {0, 4, 4}},
		},
		{
			name:   "a track without a number",
			tracks: [][2]int{{0, 1}, {0, 0}, {0, 3}},
			want:   []place{{0, 1, 3}, {0, 0, 3}, {0, 3, 3}},
		},
		{
			name:   "no discs or numbers",
			tracks: [][2]int{{0, 0}, {0, 0}},
			want:   []place{{0, 0, 2}, {0, 0, 2}},
		},
		{name: "no tracks", tracks: nil, want: []place{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tracks := make([]catalog.Track, 0, len(tt.tracks))
			for _, track := range tt.tracks {
				tracks = append(tracks, catalog.Track{Source: "local", Ref: "r", Disc: track[0], Number: track[1]})
			}

			got := make([]place, 0, len(tracks))
			for _, item := range QueueOf(tracks) {
				got = append(got, place{disc: item.Disc, number: item.Number, count: item.TrackCount})
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestListQueue covers the queue items of a list's tracks: each keeps its own album and ref and
// names the list as where it was queued from.
func TestListQueue(t *testing.T) {
	t.Parallel()

	from := catalog.Origin{Source: "youtube:5", Ref: "PL1"}
	tracks := []catalog.Track{
		{Source: "youtube:5", Ref: "v1", AlbumRef: "a1", Disc: 2},
		{Source: "youtube:5", Ref: "v2", AlbumRef: "a2"},
	}

	items := ListQueue(tracks, from)

	assert.Len(t, items, 2)
	assert.Equal(t, "v2", items[1].Ref)
	assert.Equal(t, "a2", items[1].AlbumRef)
	assert.Equal(t, from, items[1].From)
	assert.Zero(t, items[0].TrackCount, "no item counts its disc")
	assert.Empty(t, ListQueue(nil, from))
}
