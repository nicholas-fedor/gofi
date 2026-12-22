// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestItemOf covers ItemOf carrying a track's source key, ref, album ref, and the display metadata
// the player shows into the queue item unchanged.
//
// The metadata includes the format and track number. The refs carry over whatever form they take,
// and unknown metadata is left at its zero value rather than filled in. A disc past the first is
// kept and disc 1 is not, because only a later disc says the album has several.
func TestItemOf(t *testing.T) {
	t.Parallel()

	// tests lists each track and the queue item it should give.
	tests := []struct {
		// name names the case.
		name string
		// track is the track ItemOf is given.
		track catalog.Track
		// want is the item ItemOf should return.
		want Item
	}{
		{
			name: "server track with full metadata",
			track: catalog.Track{
				Source: "subsonic:3", Ref: "tr-1", Title: "Blue in Green", Artist: "Miles Davis",
				Album: "Kind of Blue", AlbumRef: "al-7", Genre: "Jazz", Format: audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100},
				Year: 1959, Disc: 1, Number: 3, Duration: 5*time.Minute + 37*time.Second,
			},
			want: Item{
				Source: "subsonic:3", Ref: "tr-1", Title: "Blue in Green", Artist: "Miles Davis",
				Album: "Kind of Blue", AlbumRef: "al-7", Format: audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100},
				Year: 1959, Number: 3, Duration: 5*time.Minute + 37*time.Second,
			},
		},
		{
			name: "track on a later disc",
			track: catalog.Track{
				Source: "jellyfin:2", Ref: "it-9", Title: "Teardrop", Album: "Mezzanine", Disc: 2, Number: 4,
				Duration: 5*time.Minute + 29*time.Second,
			},
			want: Item{
				Source: "jellyfin:2", Ref: "it-9", Title: "Teardrop", Album: "Mezzanine", Disc: 2, Number: 4,
				Duration: 5*time.Minute + 29*time.Second,
			},
		},
		{
			name: "local file keeps its path as the ref",
			track: catalog.Track{
				Source: "local", Ref: "/music/Kind of Blue/01 So What.flac", Title: "So What",
				Artist: "Miles Davis", Album: "Kind of Blue", AlbumRef: "Miles Davis\x1fKind of Blue", Year: 0,
				Duration: 9*time.Minute + 22*time.Second,
			},
			want: Item{
				Source: "local", Ref: "/music/Kind of Blue/01 So What.flac", Title: "So What",
				Artist: "Miles Davis", Album: "Kind of Blue", AlbumRef: "Miles Davis\x1fKind of Blue", Year: 0,
				Duration: 9*time.Minute + 22*time.Second,
			},
		},
		{
			name: "unknown metadata stays empty",
			track: catalog.Track{
				Source: "plex:7", Ref: "/library/parts/42/1700000000/file.flac", Title: "", Artist: "",
				Album: "", Year: 0, Duration: 0,
			},
			want: Item{
				Source: "plex:7", Ref: "/library/parts/42/1700000000/file.flac", Title: "", Artist: "",
				Album: "", Year: 0, Duration: 0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, ItemOf(tt.track))
		})
	}
}

// TestIsTrack covers an item being a track. It is one with the same ref from the same source, and
// never the track of another source. The zero item is never a track.
func TestIsTrack(t *testing.T) {
	t.Parallel()

	item := Item{Source: "local", Ref: "/m/a.flac"}

	assert.True(t, item.IsTrack(&catalog.Track{Source: "local", Ref: "/m/a.flac"}))
	assert.False(t, item.IsTrack(&catalog.Track{Source: "subsonic:3", Ref: "/m/a.flac"}), "another source's")
	assert.False(t, item.IsTrack(&catalog.Track{Source: "local", Ref: "/m/b.flac"}))

	var none Item

	assert.False(t, none.IsTrack(&catalog.Track{}), "the zero item is no track")
}

// TestIsOfAlbum covers an item coming from an album by its source, title, and artist.
func TestIsOfAlbum(t *testing.T) {
	t.Parallel()

	item := Item{Source: "local", Album: "Mezzanine", Artist: "Massive Attack"}

	assert.True(t, item.IsOfAlbum(&catalog.Album{Source: "local", Title: "Mezzanine", Artist: "Massive Attack"}))
	assert.False(t, item.IsOfAlbum(&catalog.Album{Source: "plex:1", Title: "Mezzanine", Artist: "Massive Attack"}))
	assert.False(t, item.IsOfAlbum(&catalog.Album{Source: "local", Title: "Protection", Artist: "Massive Attack"}))
	assert.False(t, item.IsOfAlbum(&catalog.Album{Source: "local", Title: "Mezzanine", Artist: "Tricky"}))
}

// TestIsFrom covers an item queued from a list, and one queued from none, which is from no list.
func TestIsFrom(t *testing.T) {
	t.Parallel()

	mix := catalog.Origin{Source: "playlists", Ref: "7"}
	item := Item{From: mix}

	assert.True(t, item.IsFrom(mix))
	assert.False(t, item.IsFrom(catalog.Origin{Source: "playlists", Ref: "8"}))

	var none Item

	assert.False(t, none.IsFrom(catalog.Origin{Source: "", Ref: ""}), "an item from no list is from none")
}

// TestQueueFrom covers the queue that plays a list from a row:
//   - the rows that cannot play are left out.
//   - the row played from starts at its index among the rows that can play.
//   - a row that cannot play starts at the first playable row after it.
//   - a row past every playable one starts past the end.
func TestQueueFrom(t *testing.T) {
	t.Parallel()

	refs := []string{"a", "b", "c", "d"}
	gone := map[int]bool{1: true, 3: true}
	item := func(at int) (Item, bool) {
		return Item{Source: "local", Ref: refs[at]}, !gone[at]
	}

	tests := []struct {
		// name names the case.
		name string
		// want are the refs of the items.
		want []string
		// from is the row played from.
		from int
		// start is the index of the item to play first.
		start int
	}{
		{name: "playable row", want: []string{"a", "c"}, from: 2, start: 1},
		{name: "row that cannot play", want: []string{"a", "c"}, from: 1, start: 1},
		{name: "no playable row after", want: []string{"a", "c"}, from: 3, start: 2},
		{name: "first row", want: []string{"a", "c"}, from: 0, start: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			items, start := From(len(refs), item, tt.from)

			got := make([]string, 0, len(items))
			for i := range items {
				got = append(got, items[i].Ref)
			}

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.start, start)
		})
	}

	items, start := From(0, item, 0)
	assert.Empty(t, items)
	assert.Zero(t, start)
}

// TestQueueOf covers the queue items of the album detail board's tracks. The items keep the tracks'
// order, sources, refs, and metadata, and each track's number. Each item has the album's count of
// 11, and no disc, since the album has one disc.
func TestQueueOf(t *testing.T) {
	t.Parallel()

	tracks := detailTracks()
	items := Of(tracks)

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
//   - each disc of an album of several discs counts its own tracks and keeps its number, even disc
//     1 and a track without a disc.
//   - a disc whose listing leaves out a track counts up to its highest number.
//   - a track with no number keeps the count without a number.
//   - an album without discs or numbers counts its tracks.
func TestQueueOfPlaces(t *testing.T) {
	t.Parallel()

	// place is where an item sits, by its disc, number, and count.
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
			for _, item := range Of(tracks) {
				got = append(got, place{disc: item.Disc, number: item.Number, count: item.TrackCount})
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestListQueue covers the queue items of a list's tracks. Each has its track's album and ref, and
// records the list as where it was queued from.
func TestListQueue(t *testing.T) {
	t.Parallel()

	from := catalog.Origin{Source: "youtube:5", Ref: "PL1"}
	tracks := []catalog.Track{
		{Source: "youtube:5", Ref: "v1", AlbumRef: "a1", Disc: 2},
		{Source: "youtube:5", Ref: "v2", AlbumRef: "a2"},
	}

	items := OfList(tracks, from)

	assert.Len(t, items, 2)
	assert.Equal(t, "v2", items[1].Ref)
	assert.Equal(t, "a2", items[1].AlbumRef)
	assert.Equal(t, from, items[1].From)
	assert.Zero(t, items[0].TrackCount, "no item counts its disc")
	assert.Empty(t, OfList(nil, from))
}

// minSec builds a length from minutes and seconds.
//
// Parameters:
//   - minutes: the whole minutes.
//   - seconds: the seconds past them.
//
// Returns:
//   - time.Duration: the length.
func minSec(minutes, seconds int) time.Duration {
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
}

// detailTracks returns the eleven tracks of Mezzanine as the board of the album detail lists them,
// from the local files as 16-bit FLAC at 44.1 kHz.
//
// Returns:
//   - []catalog.Track: the tracks, in album order.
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
