// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
)

// ExtendTo puts the cursor on a track a click picked and picks the tracks from the anchor to it,
// in place of the tracks picked before, as shift and a click do. While nothing is picked, the range
// starts at the track under the cursor before the click.
//
// Parameters:
//   - index: the track's place in the list.
func (l *List) ExtendTo(index int) {
	from := l.Pos.Cursor

	l.Point(index)
	l.sel.Range(from, l.Pos.Cursor, paging.Places)
}

// Picked returns the tracks the user picked, in the list's order.
//
// Returns:
//   - []catalog.Track: the tracks, or nil while none is picked.
func (l *List) Picked() []catalog.Track {
	places := l.PickedPlaces()
	if len(places) == 0 {
		return nil
	}

	tracks := make([]catalog.Track, 0, len(places))
	for _, at := range places {
		tracks = append(tracks, l.Tracks[at])
	}

	return tracks
}

// PickedPlaces returns the places of the tracks the user picked, in the list's order.
//
// Returns:
//   - []int: the places, or nil while none is picked.
func (l *List) PickedPlaces() []int {
	var places []int

	for _, at := range l.sel.Keys() {
		if at < len(l.Tracks) {
			places = append(places, at)
		}
	}

	return places
}

// SelectAt puts the cursor on a track a click picked, and picks it, or drops it while it is picked,
// as ctrl and a click do.
//
// Parameters:
//   - index: the track's place in the list.
func (l *List) SelectAt(index int) {
	l.Point(index)

	if l.Pos.Cursor < len(l.Tracks) {
		l.sel.Toggle(l.Pos.Cursor)
	}
}

// SelectKey acts on a key that picks tracks: t picks the one under the cursor or drops it, shift
// and up or down pick a range from the anchor, and esc drops every one picked.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the list took the key.
func (l *List) SelectKey(key string) bool {
	cursor := func() (int, bool) { return l.Pos.Cursor, l.Pos.Cursor < len(l.Tracks) }

	return l.sel.Key(key, cursor, func(step string) int {
		l.Move(step)

		return l.Pos.Cursor
	}, paging.Places)
}

// Selected reports whether the user picked a track.
//
// Parameters:
//   - index: the track's place in the list.
//
// Returns:
//   - bool: whether the track is picked.
func (l *List) Selected(index int) bool {
	return l.sel.Has(index)
}

// Selecting returns how many tracks the user picked.
//
// Returns:
//   - int: the count, 0 while none is picked.
func (l *List) Selecting() int {
	return l.sel.Len()
}

// Unselect drops every track the user picked, as a plain click does.
func (l *List) Unselect() {
	l.sel.Clear()
}
