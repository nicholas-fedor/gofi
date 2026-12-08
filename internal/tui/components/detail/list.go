// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// List is the track list of a detail. It holds its tracks once they load, or why they did not.
// It also holds the cursor on them and how many of them show. The tracks load under a
// generation, so an answer asked for before a refresh is dropped.
type List struct {
	// Err is why the tracks could not be loaded, or nil.
	Err error
	// Selection is the tracks the user picked.
	//
	// The views read it and clear it. The list's keys and clicks pick the tracks, since they move the
	// cursor too.
	Selection paging.Selection[int]
	// Tracks are the tracks in the order the detail lists them, once they have loaded: an album's
	// in disc and track order, or a playlist's in playlist order.
	Tracks []catalog.Track
	// Pos is the cursor and the first visible track.
	Pos paging.Position
	// Rows is how many tracks fit in the panel, or 0 until Resize gives the panel height.
	Rows int
	// Gen is the generation the tracks were last asked for in.
	Gen uint64
	// Loaded reports whether the tracks have arrived, so an empty list is told from one that is
	// still loading.
	Loaded bool
}

// DoubleClick plays from a track whose row the user double-clicked.
//
// It puts the cursor on the track first. A double-click on any other zone does nothing.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//   - play: plays from the track under the cursor.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is a track row of the list.
func (l *List) DoubleClick(tag any, play func() tea.Cmd) (tea.Cmd, bool) {
	zone, ok := tag.(RowZone)
	if !ok {
		return nil, false
	}

	l.Point(zone.Index)

	return play(), true
}

// Land stores the tracks of an answer or why they could not be loaded. It keeps the cursor on a
// track.
//
// Parameters:
//   - tracks: the tracks, which Land copies.
//   - err: why the tracks could not be loaded, or nil.
func (l *List) Land(tracks []catalog.Track, err error) {
	l.Err = err
	l.Tracks = slices.Clone(tracks)
	l.Loaded = err == nil
	l.Pos.Cursor = max(min(l.Pos.Cursor, len(l.Tracks)-1), 0)
}

// Move moves the cursor for a movement key and scrolls the list to show it.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether key is a movement key.
func (l *List) Move(key string) bool {
	if !paging.Moves(key) {
		return false
	}

	l.Pos.Cursor = paging.Moved(l.Pos.Cursor, len(l.Tracks), l.Rows, key)
	l.Pos.Show(l.Rows, len(l.Tracks))

	return true
}

// Point puts the cursor on a track that a click picked.
//
// Parameters:
//   - index: the track's place in the list.
func (l *List) Point(index int) {
	l.Pos.Point(index, l.Rows, len(l.Tracks))
}

// Resize fits the list to the height of the panel the detail draws in.
//
// Parameters:
//   - height: the panel height in rows, including its border.
func (l *List) Resize(height int) {
	l.Rows = TrackRows(height)
	l.Pos.Fit(l.Rows, len(l.Tracks))
}

// ScrollTo shows the window of tracks that a press or a drag on the detail's scrollbar scrolls to.
// The cursor stays on its track, which may then lie outside the window.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - bool: whether the window is of the detail's scrollbar.
func (l *List) ScrollTo(to scrollbar.To) bool {
	if _, ok := to.ID.(barID); !ok {
		return false
	}

	l.Pos.ScrollTo(to.First, to.Visible, len(l.Tracks))

	return true
}

// Start readies the list for tracks asked for in a generation. It drops the tracks loaded so far
// and the tracks the user picked. The detail then shows its loading row until the answer arrives.
// It puts the cursor on the first track.
//
// Parameters:
//   - gen: the generation, which the answer must match to be stored.
func (l *List) Start(gen uint64) {
	l.Gen = gen
	l.Err, l.Tracks, l.Loaded = nil, nil, false
	l.Pos = paging.Position{Cursor: 0, Offset: 0, Free: false}
	l.Selection.Clear()
}

// Totals returns the track count and the length of the album or playlist the list shows.
//
// The count is the number of loaded tracks, or the source's own count until they load. The
// length is the source's own, or the sum of the loaded tracks when the source reports none.
//
// Parameters:
//   - tracks: the track count the source reports, or 0 for none.
//   - length: the length the source reports, or 0 for none.
//
// Returns:
//   - int: the track count, or -1 when unknown.
//   - [time.Duration]: the length, or 0 when unknown.
func (l *List) Totals(tracks int, length time.Duration) (int, time.Duration) {
	count := -1

	switch {
	case l.Loaded:
		count = len(l.Tracks)
	case tracks > 0:
		count = tracks
	default:
		// The count is unknown until the tracks load.
	}

	total := length
	if total <= 0 {
		for i := range l.Tracks {
			total += l.Tracks[i].Duration
		}
	}

	return count, total
}

// Wheel scrolls the tracks 3 rows for a step of the wheel, and leaves the cursor on its track.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
func (l *List) Wheel(key string) {
	l.Pos.Wheel(key, l.Rows, len(l.Tracks))
}

// TrackRows returns how many tracks fit in a detail panel.
//
// Parameters:
//   - height: the panel height in rows, including its border.
//
// Returns:
//   - int: the number of track rows, or 0 when none fit.
func TrackRows(height int) int {
	return max(height-style.BorderCells-headRows-table.HeaderRows, 0)
}
