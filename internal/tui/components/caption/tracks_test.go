// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestTrackPlace covers a track's place on its album:
//   - its number and its disc's count.
//   - the number alone while the count is not known.
//   - the disc first on an album of several discs.
//   - nothing while the disc and the number are both unknown.
func TestTrackPlace(t *testing.T) {
	t.Parallel()

	// tests lists each disc, number and count with the place they read.
	tests := []struct {
		name                string
		want                string
		disc, number, count int
	}{
		{name: "number and count", disc: 0, number: 6, count: 11, want: "track 6 of 11"},
		{name: "number alone", disc: 0, number: 6, count: 0, want: "track 6"},
		{name: "several discs", disc: 2, number: 3, count: 9, want: "disc 2 · track 3 of 9"},
		{name: "first of several discs", disc: 1, number: 3, count: 9, want: "disc 1 · track 3 of 9"},
		{name: "a disc without a number", disc: 2, number: 0, count: 9, want: "disc 2"},
		{name: "a count without a number", disc: 0, number: 0, count: 9, want: ""},
		{name: "nothing known", disc: 0, number: 0, count: 0, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, TrackPlace(tt.disc, tt.number, tt.count))
		})
	}
}

// TestTrackNumbers covers the numbers of an album's tracks: each track's number on its disc,
// the disc before it on an album of several discs, and the position for a track whose number is
// not known.
func TestTrackNumbers(t *testing.T) {
	t.Parallel()

	// track builds a track on a disc with a number.
	track := func(disc, number int) catalog.Track {
		return catalog.Track{Disc: disc, Number: number}
	}

	// discs builds an album of discs holding counts tracks each, numbered from 1 on each disc.
	discs := func(counts ...int) []catalog.Track {
		var tracks []catalog.Track

		for disc, count := range counts {
			for number := 1; number <= count; number++ {
				tracks = append(tracks, track(disc+1, number))
			}
		}

		return tracks
	}

	// numbered lists the numbers of an album of discs holding counts tracks each, each padded
	// to digits.
	numbered := func(digits int, counts ...int) []string {
		var numbers []string

		for disc, count := range counts {
			for number := 1; number <= count; number++ {
				numbers = append(numbers, fmt.Sprintf("%d-%0*d", disc+1, digits, number))
			}
		}

		return numbers
	}

	// tests lists albums at the edges of the padding: discs of 9, 10 and 12 tracks, and single
	// discs, which are never padded.
	tests := []struct {
		name   string
		tracks []catalog.Track
		want   []string
	}{
		{"one disc", []catalog.Track{track(1, 1), track(1, 2), track(1, 12)}, []string{"1", "2", "12"}},
		{"one disc of ten", discs(10), []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}},
		{"discs of nine", discs(9, 3), numbered(1, 9, 3)},
		{"a disc of ten", discs(10, 2), numbered(2, 10, 2)},
		{"a second disc of ten", discs(3, 10), numbered(2, 3, 10)},
		{"a disc of twelve", discs(12, 11), numbered(2, 12, 11)},
		{"no disc", []catalog.Track{track(0, 3), track(0, 4)}, []string{"3", "4"}},
		{"two discs", []catalog.Track{track(1, 9), track(2, 1), track(0, 2)}, []string{"1-9", "2-1", "1-2"}},
		{"unknown numbers", []catalog.Track{track(0, 0), track(1, 0)}, []string{"1", "2"}},
		{"no tracks", nil, []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, TrackNumbers(tt.tracks))
		})
	}
}

// TestPlaylistCount covers a playlist's count: videos for the playlist of a source whose kind
// declares it plays videos, as YouTube does, tracks for any other, separated thousands, and
// nothing for an unknown count. Without declarations every playlist counts tracks.
func TestPlaylistCount(t *testing.T) {
	t.Parallel()

	kinds := &accountstest.Accounts{}

	assert.Equal(t, "1 video", PlaylistCount("youtube:4", 1, kinds))
	assert.Equal(t, "1,287 videos", PlaylistCount("youtube:4", 1287, kinds))
	assert.Equal(t, "1 track", PlaylistCount("subsonic:1", 1, kinds))
	assert.Equal(t, "42 tracks", PlaylistCount("gofi", 42, kinds))
	assert.Empty(t, PlaylistCount("youtube:4", 0, kinds))
	assert.Equal(t, "4 tracks", PlaylistCount("youtube:4", 4, nil))
}

// TestPlaylistMark covers the mark after a playlist's title: smart for a smart playlist, even a
// read-only one, read-only for a playlist its source refuses changes to, and none for any other.
func TestPlaylistMark(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		playlist catalog.Playlist
		want     string
	}{
		{name: "smart", playlist: catalog.Playlist{Smart: true}, want: "smart"},
		{name: "smart and read-only", playlist: catalog.Playlist{Smart: true, ReadOnly: true}, want: "smart"},
		{name: "read-only", playlist: catalog.Playlist{ReadOnly: true}, want: "read-only"},
		{name: "editable", playlist: catalog.Playlist{}, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, PlaylistMark(&tc.playlist))
		})
	}
}
