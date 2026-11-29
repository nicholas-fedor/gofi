// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
)

// RowKey identifies one result row, so the cursor stays on the same match when answers
// arrive and the rows move.
type RowKey struct {
	// Key is the Key of the source the match comes from, or "" for the first row.
	Key string
	// Kind is the kind of match, such as [KindAlbum].
	Kind resultKind
	// Index is the match's place among its source's matches of its kind.
	Index int
}

// AtTop reports whether the cursor is on the first row of the results, or there is no row, so
// that up leaves the results for the input.
//
// Returns:
//   - bool: whether no row is above the cursor.
func (l *List) AtTop() bool {
	lines, at := l.frame(l.rows)
	items := itemLines(lines)

	return len(items) == 0 || at == items[0]
}

// FocusedAlbum returns the album under the cursor, whose source Key and Ref load its tracks.
//
// Returns:
//   - catalog.Album: the album.
//   - bool: whether the cursor is on an album.
func (l *List) FocusedAlbum() (catalog.Album, bool) {
	return focusedOf(l, KindAlbum, func(found *catalog.Results) []catalog.Album { return found.Albums })
}

// FocusedArtist returns the artist under the cursor, whose source Key and Ref list their
// albums.
//
// Returns:
//   - catalog.Artist: the artist.
//   - bool: whether the cursor is on an artist.
func (l *List) FocusedArtist() (catalog.Artist, bool) {
	return focusedOf(l, KindArtist, func(found *catalog.Results) []catalog.Artist { return found.Artists })
}

// FocusedPlaylist returns the playlist under the cursor, whose source Key and Ref load its
// videos.
//
// Returns:
//   - catalog.Playlist: the playlist.
//   - bool: whether the cursor is on a playlist.
func (l *List) FocusedPlaylist() (catalog.Playlist, bool) {
	return focusedOf(l, KindPlaylist, func(found *catalog.Results) []catalog.Playlist { return found.Playlists })
}

// FocusedTrack returns the track under the cursor, to play or add.
//
// Returns:
//   - catalog.Track: the track.
//   - bool: whether the cursor is on a track.
func (l *List) FocusedTrack() (catalog.Track, bool) {
	return focusedOf(l, KindTrack, func(found *catalog.Results) []catalog.Track { return found.Tracks })
}

// Follow keeps the cursor's line in view after the lines change.
func (l *List) Follow() {
	lines, at := l.frame(l.rows)

	l.offset = scrollTo(l.offset, at, l.rows, len(lines))
}

// Move moves the cursor across the rows for a movement key: up, down, home, end, page up and
// page down.
//
// The cursor skips headers, labels and blank lines.
//
// Parameters:
//   - key: the key press.
func (l *List) Move(key string) {
	lines, at := l.frame(l.rows)

	items := itemLines(lines)
	if len(items) == 0 {
		return
	}

	current := max(indexOf(items, at), 0)
	l.pick(lines, items[paging.Moved(current, len(items), max(l.rows-1, 1), key)])
}

// NextGroup moves the cursor to the first row of the next group that shows rows, or back to
// the first group after the last one.
func (l *List) NextGroup() {
	lines, at := l.frame(l.rows)

	items := itemLines(lines)
	if len(items) == 0 {
		return
	}

	next := items[0]

	for _, index := range items {
		if lines[index].group > lines[at].group {
			next = index

			break
		}
	}

	l.pick(lines, next)
}

// Select puts the cursor on a row and keeps its line in view.
//
// Parameters:
//   - row: the row, such as the one a [RowZone] shows.
func (l *List) Select(row RowKey) {
	l.cursor = row
	l.Follow()
}

// Selected returns the row under the cursor.
//
// Returns:
//   - RowKey: the row.
//   - bool: whether there is a row under the cursor.
func (l *List) Selected() (RowKey, bool) {
	line, ok := l.cursorLine()
	if !ok {
		return RowKey{Key: "", Kind: 0, Index: 0}, false
	}

	return RowKey{Key: l.groups[line.group].Source.Key, Kind: line.kind, Index: line.index}, true
}

// cursorLine returns the line under the cursor.
//
// Returns:
//   - resultLine: the line, which is a row.
//   - bool: whether there is a row under the cursor.
func (l *List) cursorLine() (resultLine, bool) {
	lines, at := l.frame(l.rows)
	if at < 0 {
		return resultLine{group: 0, index: 0, what: 0, kind: 0}, false
	}

	return lines[at], true
}

// firstRow returns the first row of the lines that plays in full, or the first row when none
// does.
//
// Parameters:
//   - lines: the lines of the results.
//
// Returns:
//   - int: the index of the row, or -1 when no line is a row.
func (l *List) firstRow(lines []resultLine) int {
	first := -1

	for i := range lines {
		if lines[i].what != lineItem {
			continue
		}

		if !l.heldBack(&lines[i]) {
			return i
		}

		if first < 0 {
			first = i
		}
	}

	return first
}

// frame returns the lines of the results for a panel rows lines tall, and the line the cursor
// is on. When every source is searched, the lines are cut to fit, so the cursor only reaches
// rows that show. When one source is searched, every line is returned and the view scrolls.
//
// Parameters:
//   - rows: how many lines fit inside the panel, or 0 or less for no limit.
//
// Returns:
//   - []resultLine: the lines.
//   - int: the index of the cursor's line, or -1 when there is no row to select.
func (l *List) frame(rows int) ([]resultLine, int) {
	lines := l.lines(rows)

	return lines, l.locate(lines)
}

// heldBack reports whether a line is a track that does not play in full, which the search
// draws dim.
//
// Parameters:
//   - line: the line.
//
// Returns:
//   - bool: whether it is such a track.
func (l *List) heldBack(line *resultLine) bool {
	if line.kind != KindTrack {
		return false
	}

	return l.avail(&l.groups[line.group].Results.Tracks[line.index]) != catalog.Available
}

// locate returns the index of the cursor's line among lines. A cursor whose row no longer shows
// falls back to the nearest earlier row of the same kind. Failing that, it falls back to the
// group's first row, and then to the first row of all that plays in full. So the cursor never
// starts on a track that does not play in full while another row shows.
//
// Parameters:
//   - lines: the lines of the results.
//
// Returns:
//   - int: the index of the cursor's line, or -1 when no line is a row.
func (l *List) locate(lines []resultLine) int {
	found := -1

	for i := range lines {
		line := &lines[i]
		if line.what != lineItem || l.groups[line.group].Source.Key != l.cursor.Key {
			continue
		}

		if found < 0 || (line.kind == l.cursor.Kind && line.index <= l.cursor.Index) {
			found = i
		}
	}

	if found < 0 {
		return l.firstRow(lines)
	}

	return found
}

// pick puts the cursor on one line and scrolls it into view.
//
// Parameters:
//   - lines: the lines of the results.
//   - at: the index of the line, which must be a row.
func (l *List) pick(lines []resultLine, at int) {
	line := &lines[at]

	l.cursor = RowKey{Key: l.groups[line.group].Source.Key, Kind: line.kind, Index: line.index}
	l.reveal(lines, at)
}

// reveal scrolls so that line at shows. When that line is the first row, it scrolls back to the
// top, so the first group's header shows with it.
//
// Parameters:
//   - lines: the lines of the results.
//   - at: the index of the line to show, or -1 for none.
func (l *List) reveal(lines []resultLine, at int) {
	if at == slices.IndexFunc(lines, func(line resultLine) bool { return line.what == lineItem }) {
		l.offset = 0

		return
	}

	l.offset = scrollTo(l.offset, at, l.rows, len(lines))
}

// indexOf returns where value is in values.
//
// Parameters:
//   - values: the values to search.
//   - value: the value to find.
//
// Returns:
//   - int: the index, or -1 when value is not there.
func indexOf(values []int, value int) int {
	for i, each := range values {
		if each == value {
			return i
		}
	}

	return -1
}

// itemLines returns the indexes of the lines that are rows.
//
// Parameters:
//   - lines: the lines of the results.
//
// Returns:
//   - []int: the indexes, in order.
func itemLines(lines []resultLine) []int {
	items := make([]int, 0, len(lines))

	for i := range lines {
		if lines[i].what == lineItem {
			items = append(items, i)
		}
	}

	return items
}

// scrollTo returns the first line to show so that line at shows in a panel rows lines tall.
//
// Parameters:
//   - offset: the current first line.
//   - at: the line to show, or -1 for none.
//   - rows: how many lines fit, or 0 or less when not known.
//   - total: how many lines there are.
//
// Returns:
//   - int: the new first line.
func scrollTo(offset, at, rows, total int) int {
	if at <= 0 || rows <= 0 {
		return 0
	}

	return paging.Scrolled(offset, at, rows, total)
}

// focusedOf returns the match of one kind under the cursor, from the matches of its kind that
// of picks out of the results of the cursor's group.
//
// Parameters:
//   - list: the results.
//   - kind: the kind of match.
//   - of: picks the matches of the kind out of a group's results.
//
// Returns:
//   - T: the match.
//   - bool: whether the cursor is on a match of the kind.
//
//nolint:ireturn // T is the concrete type of a match, not an interface.
func focusedOf[T any](list *List, kind resultKind, of func(found *catalog.Results) []T) (T, bool) {
	line, ok := list.cursorLine()
	if !ok || line.kind != kind {
		var none T

		return none, false
	}

	return of(&list.groups[line.group].Results)[line.index], true
}
