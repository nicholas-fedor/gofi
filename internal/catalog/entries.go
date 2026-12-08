// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

// PlaylistEntry names one entry of a playlist by its track. An edit finds the entry again in the
// playlist as its source keeps it. A position would not do, since a listing of the playlist leaves
// out the tracks its source cannot play.
type PlaylistEntry struct {
	// Track is the Ref of the entry's track.
	Track string
	// Copy counts the entries of the same track before this one, from 0.
	Copy int
}

// EntryAt returns the entry at a position of a playlist's tracks.
//
// Parameters:
//   - tracks: the playlist's tracks, in playlist order.
//   - at: the position, from 0, within tracks.
//
// Returns:
//   - PlaylistEntry: the entry.
func EntryAt(tracks []Track, at int) PlaylistEntry {
	entry := PlaylistEntry{Track: tracks[at].Ref, Copy: 0}

	for i := range at {
		if tracks[i].Ref == entry.Track {
			entry.Copy++
		}
	}

	return entry
}

// FindEntry returns the position of an entry among a playlist's items, as its source lists them.
//
// Parameters:
//   - items: the playlist's items, in playlist order.
//   - ref: returns the Ref of an item's track.
//   - entry: the entry to find.
//
// Returns:
//   - int: the entry's position, from 0.
//   - bool: whether the entry is among the items.
func FindEntry[T any](items []T, ref func(item *T) string, entry PlaylistEntry) (int, bool) {
	seen := 0

	for i := range items {
		if ref(&items[i]) != entry.Track {
			continue
		}

		if seen == entry.Copy {
			return i, true
		}

		seen++
	}

	return 0, false
}

// MovedTo returns where an entry ends up when it moves to follow another, counted in the playlist
// as it is after the move.
//
// Parameters:
//   - from: the entry's position, from 0.
//   - after: the position of the entry it is to follow, from 0, or -1 to move it first.
//
// Returns:
//   - int: the entry's position after the move.
func MovedTo(from, after int) int {
	if after < from {
		return after + 1
	}

	return after
}
