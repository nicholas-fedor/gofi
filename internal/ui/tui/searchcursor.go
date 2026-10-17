// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// searchPick identifies one result row, so the cursor stays on the same match when answers
// arrive and the rows move.
type searchPick struct {
	// key is the Key of the source the match comes from, or "" for the first row.
	key string
	// kind is the kind of match.
	kind resultKind
	// index is the match's place among its source's matches of its kind.
	index int
}

// firstRow returns the first row of the lines that plays in full, or the first row when none
// does.
//
// Parameters:
//   - lines: the lines of the results.
//
// Returns:
//   - int: the index of the row, or -1 when no line is a row.
func (s *searchState) firstRow(lines []searchLine) int {
	first := -1

	for i := range lines {
		if lines[i].what != lineItem {
			continue
		}

		if !s.heldBack(&lines[i]) {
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
//   - []searchLine: the lines.
//   - int: the index of the cursor's line, or -1 when there is no row to select.
func (s *searchState) frame(rows int) ([]searchLine, int) {
	lines := s.lines(rows)

	return lines, s.locate(lines)
}

// follow keeps the cursor's line in view after the lines change.
func (s *searchState) follow() {
	lines, at := s.frame(s.rows)

	s.offset = scrollTo(s.offset, at, s.rows, len(lines))
}

// heldBack reports whether a line is a track that does not play in full, which the search
// draws dim.
//
// Parameters:
//   - line: the line.
//
// Returns:
//   - bool: whether it is such a track.
func (s *searchState) heldBack(line *searchLine) bool {
	if line.kind != kindTrack {
		return false
	}

	return isGone(s.gone, &s.groups[line.group].results.Tracks[line.index])
}

// locate returns the index of the cursor's line among lines. A cursor whose row no longer
// shows falls back to the nearest earlier row of the same kind, then the group's first row,
// then the first row of all that plays in full, so the cursor never starts on a track that does
// not while another row shows.
//
// Parameters:
//   - lines: the lines of the results.
//
// Returns:
//   - int: the index of the cursor's line, or -1 when no line is a row.
func (s *searchState) locate(lines []searchLine) int {
	found := -1

	for i := range lines {
		line := &lines[i]
		if line.what != lineItem || s.groups[line.group].source.Key != s.cursor.key {
			continue
		}

		if found < 0 || (line.kind == s.cursor.kind && line.index <= s.cursor.index) {
			found = i
		}
	}

	if found < 0 {
		return s.firstRow(lines)
	}

	return found
}

// move moves the cursor across the rows for a movement key: up, down, home, end, page up and
// page down. The cursor skips headers, labels and blank lines.
//
// Parameters:
//   - key: the key press.
func (s *searchState) move(key string) {
	lines, at := s.frame(s.rows)

	items := itemLines(lines)
	if len(items) == 0 {
		return
	}

	current := max(indexOf(items, at), 0)
	s.pick(lines, items[paging.Moved(current, len(items), max(s.rows-1, 1), key)])
}

// nextGroup moves the cursor to the first row of the next group that shows rows, or back to
// the first group after the last one.
func (s *searchState) nextGroup() {
	lines, at := s.frame(s.rows)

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

	s.pick(lines, next)
}

// pick puts the cursor on one line and scrolls it into view.
//
// Parameters:
//   - lines: the lines of the results.
//   - at: the index of the line, which must be a row.
func (s *searchState) pick(lines []searchLine, at int) {
	line := &lines[at]

	s.cursor = searchPick{key: s.groups[line.group].source.Key, kind: line.kind, index: line.index}
	s.reveal(lines, at)
}

// resize sets how many lines fit inside the panel, which decides how the results are cut and
// scrolled. The view lays out with the panel it draws, so callers set the same height here.
//
// Parameters:
//   - rows: the inside height of the panel.
func (s *searchState) resize(rows int) {
	s.rows = rows
	s.follow()
}

// reveal scrolls so that line at shows, and back to the top when it is the first row, so the
// first group's header shows with it.
//
// Parameters:
//   - lines: the lines of the results.
//   - at: the index of the line to show, or -1 for none.
func (s *searchState) reveal(lines []searchLine, at int) {
	if at == slices.IndexFunc(lines, func(line searchLine) bool { return line.what == lineItem }) {
		s.offset = 0

		return
	}

	s.offset = scrollTo(s.offset, at, s.rows, len(lines))
}

// selected returns the row under the cursor.
//
// Returns:
//   - searchLine: the row.
//   - bool: whether there is a row under the cursor.
func (s *searchState) selected() (searchLine, bool) {
	lines, at := s.frame(s.rows)
	if at < 0 {
		return searchLine{group: 0, index: 0, what: 0, kind: 0}, false
	}

	return lines[at], true
}

// selectedAlbum returns the album under the cursor, whose source Key and Ref load its tracks.
//
// Returns:
//   - sources.Album: the album.
//   - bool: whether the cursor is on an album.
func (s *searchState) selectedAlbum() (sources.Album, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindAlbum {
		return sources.Album{}, false
	}

	return s.groups[line.group].results.Albums[line.index], true
}

// selectedArtist returns the artist under the cursor, whose source Key and Ref list their
// albums.
//
// Returns:
//   - sources.Artist: the artist.
//   - bool: whether the cursor is on an artist.
func (s *searchState) selectedArtist() (sources.Artist, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindArtist {
		return sources.Artist{}, false
	}

	return s.groups[line.group].results.Artists[line.index], true
}

// selectedPlaylist returns the playlist under the cursor, whose source Key and Ref load its
// videos.
//
// Returns:
//   - sources.Playlist: the playlist.
//   - bool: whether the cursor is on a playlist.
func (s *searchState) selectedPlaylist() (sources.Playlist, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindPlaylist {
		return sources.Playlist{}, false
	}

	return s.groups[line.group].results.Playlists[line.index], true
}

// selectedTrack returns the track under the cursor, to play or add.
//
// Returns:
//   - sources.Track: the track.
//   - bool: whether the cursor is on a track.
func (s *searchState) selectedTrack() (sources.Track, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindTrack {
		return sources.Track{}, false
	}

	return s.groups[line.group].results.Tracks[line.index], true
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
func itemLines(lines []searchLine) []int {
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
