// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
)

// rowKey identifies one result row, so the cursor stays on the same match when answers
// arrive and the rows move.
type rowKey struct {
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
func (s *State) firstRow(lines []resultLine) int {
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
//   - []resultLine: the lines.
//   - int: the index of the cursor's line, or -1 when there is no row to select.
func (s *State) frame(rows int) ([]resultLine, int) {
	lines := s.lines(rows)

	return lines, s.locate(lines)
}

// follow keeps the cursor's line in view after the lines change.
func (s *State) follow() {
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
func (s *State) heldBack(line *resultLine) bool {
	if line.kind != kindTrack {
		return false
	}

	return s.gone(&s.groups[line.group].results.Tracks[line.index])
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
func (s *State) locate(lines []resultLine) int {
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
func (s *State) move(key string) {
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
func (s *State) nextGroup() {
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
func (s *State) pick(lines []resultLine, at int) {
	line := &lines[at]

	s.cursor = rowKey{key: s.groups[line.group].source.Key, kind: line.kind, index: line.index}
	s.reveal(lines, at)
}

// reveal scrolls so that line at shows. When that line is the first row, it scrolls back to the
// top, so the first group's header shows with it.
//
// Parameters:
//   - lines: the lines of the results.
//   - at: the index of the line to show, or -1 for none.
func (s *State) reveal(lines []resultLine, at int) {
	if at == slices.IndexFunc(lines, func(line resultLine) bool { return line.what == lineItem }) {
		s.offset = 0

		return
	}

	s.offset = scrollTo(s.offset, at, s.rows, len(lines))
}

// selected returns the row under the cursor.
//
// Returns:
//   - resultLine: the row.
//   - bool: whether there is a row under the cursor.
func (s *State) selected() (resultLine, bool) {
	lines, at := s.frame(s.rows)
	if at < 0 {
		return resultLine{group: 0, index: 0, what: 0, kind: 0}, false
	}

	return lines[at], true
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
