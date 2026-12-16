// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestItemAdded covers reading when the server added an item in the seven fractional digits
// Jellyfin sends. It also covers the zero time for a missing or malformed date.
func TestItemAdded(t *testing.T) {
	t.Parallel()

	want := time.Date(2024, time.May, 1, 10, 0, 0, 123456700, time.UTC)
	assert.Equal(t, want, (&Item{DateCreated: "2024-05-01T10:00:00.1234567Z"}).Added().UTC())
	assert.Zero(t, (&Item{}).Added())
	assert.Zero(t, (&Item{DateCreated: "yesterday"}).Added())
}

// TestItemAlbumArtistID covers the album artist a track names: the first of its album artists, or
// else the first of its artists, or none.
func TestItemAlbumArtistID(t *testing.T) {
	t.Parallel()

	// tests lists each track with the album artist ID it names.
	tests := []struct {
		// name names the case.
		name string
		// item is the track.
		item Item
		// want is the ID.
		want string
	}{
		{
			name: "album artists", want: "a9",
			item: Item{AlbumArtists: []NameID{{ID: "a9"}, {ID: "a8"}}, ArtistItems: []NameID{{ID: "a1"}}},
		},
		{name: "artists alone", item: Item{ArtistItems: []NameID{{ID: "a1"}}}, want: "a1"},
		{name: "album artist without an ID", item: Item{AlbumArtists: []NameID{{Name: "Nine"}}}, want: ""},
		{name: "neither", item: Item{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.item.AlbumArtistID())
		})
	}
}

// TestItemCodec covers naming a track's codec from its audio stream, or from its container when
// the response lists no streams. It gives no codec for a container that lists several formats.
func TestItemCodec(t *testing.T) {
	t.Parallel()

	// tests lists each item and the name Codec should give.
	tests := []struct {
		// name names the case.
		name string
		// item is the track.
		item Item
		// want is the name.
		want string
	}{
		{
			name: "audio stream",
			item: Item{Container: "mov,mp4,m4a", MediaStreams: []MediaStream{
				{Type: "EmbeddedImage", Codec: "mjpeg"}, {Type: "Audio", Codec: "alac"},
			}},
			want: "ALAC",
		},
		{name: "container", item: Item{Container: "flac"}, want: "FLAC"},
		{name: "several containers", item: Item{Container: "mov,mp4,m4a"}, want: ""},
		{name: "stream without a codec", item: Item{MediaStreams: []MediaStream{{Type: "Audio"}}}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.item.Codec())
		})
	}
}

// TestItemKbps covers a track's bitrate from its audio stream, rounded to the nearest kilobit.
// It also covers 0 for a track without an audio stream or whose stream names no bitrate.
func TestItemKbps(t *testing.T) {
	t.Parallel()

	// tests lists each item and the bitrate it should give in kilobits per second.
	tests := []struct {
		// name names the case.
		name string
		// item is the track.
		item Item
		// want is the bitrate in kbps.
		want int
	}{
		{
			name: "rounded up", want: 1011,
			item: Item{MediaStreams: []MediaStream{{Type: "EmbeddedImage", BitRate: 5}, {Type: "Audio", BitRate: 1010626}}},
		},
		{name: "rounded down", item: Item{MediaStreams: []MediaStream{{Type: "Audio", BitRate: 320499}}}, want: 320},
		{name: "no bitrate", item: Item{MediaStreams: []MediaStream{{Type: "Audio"}}}, want: 0},
		{name: "negative", item: Item{MediaStreams: []MediaStream{{Type: "Audio", BitRate: -1}}}, want: 0},
		{name: "no streams", item: Item{}, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.item.Kbps())
		})
	}
}

// TestItemLength covers a run time in ticks of 100 nanoseconds, and the run times that read as
// unknown: none, a negative one, and one too long for a duration, which would otherwise wrap.
func TestItemLength(t *testing.T) {
	t.Parallel()

	// tests lists each run time and the length it gives.
	tests := []struct {
		// name names the case.
		name string
		// ticks is the run time the server sends.
		ticks int64
		// want is the length.
		want time.Duration
	}{
		{name: "known", ticks: 1_800_000_000, want: 3 * time.Minute},
		{name: "none", ticks: 0, want: 0},
		{name: "negative", ticks: -10_000_000, want: 0},
		{name: "too long", ticks: math.MaxInt64, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, (&Item{RunTimeTicks: tt.ticks}).Length())
		})
	}
}

// TestItemGenre covers an item's first genre, and an item without genres.
func TestItemGenre(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Trip Hop", (&Item{Genres: []string{"Trip Hop", "Electronic"}}).Genre())
	assert.Empty(t, (&Item{}).Genre())
}
