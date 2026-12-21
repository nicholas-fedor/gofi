// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestEntryAt covers the entry at a position, for a track's first copy, a later copy, and a track
// that is in the playlist once.
func TestEntryAt(t *testing.T) {
	t.Parallel()

	tracks := []Track{{Ref: "a"}, {Ref: "b"}, {Ref: "a"}, {Ref: "c"}, {Ref: "a"}}

	assert.Equal(t, PlaylistEntry{Track: "a", Copy: 0}, EntryAt(tracks, 0))
	assert.Equal(t, PlaylistEntry{Track: "a", Copy: 2}, EntryAt(tracks, 4))
	assert.Equal(t, PlaylistEntry{Track: "c", Copy: 0}, EntryAt(tracks, 3))

	for at := range tracks {
		found, ok := FindEntry(tracks, func(track *Track) string { return track.Ref }, EntryAt(tracks, at))
		assert.True(t, ok)
		assert.Equal(t, at, found, "the entry at %d is found again there", at)
	}
}

// TestFindEntry covers an entry found by its track and copy, and the first copy. It also covers a
// track the items lack and a copy past the last, neither of which is an entry.
func TestFindEntry(t *testing.T) {
	t.Parallel()

	items := []string{"a", "b", "a", "c", "a"}
	ref := func(item *string) string { return *item }

	tests := []struct {
		name  string
		entry PlaylistEntry
		at    int
		found bool
	}{
		{name: "first copy", entry: PlaylistEntry{Track: "a", Copy: 0}, at: 0, found: true},
		{name: "third copy", entry: PlaylistEntry{Track: "a", Copy: 2}, at: 4, found: true},
		{name: "one copy", entry: PlaylistEntry{Track: "c", Copy: 0}, at: 3, found: true},
		{name: "no such track", entry: PlaylistEntry{Track: "z", Copy: 0}, at: 0, found: false},
		{name: "no such copy", entry: PlaylistEntry{Track: "b", Copy: 1}, at: 0, found: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			at, found := FindEntry(items, ref, tt.entry)
			assert.Equal(t, tt.found, found)
			assert.Equal(t, tt.at, at)
		})
	}
}

// TestMovedTo covers where an entry ends up after a move down, a move up, and a move to the start,
// and after a move after itself or the entry before it, which leaves it in place.
func TestMovedTo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		from, after int
		want        int
	}{
		{name: "down", from: 1, after: 3, want: 3},
		{name: "up", from: 3, after: 0, want: 1},
		{name: "to the start", from: 2, after: -1, want: 0},
		{name: "after itself", from: 2, after: 2, want: 2},
		{name: "after the one before", from: 2, after: 1, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, MovedTo(tt.from, tt.after))
		})
	}
}
