// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package help

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// keyColumn is one column of keys in the help overlay.
type keyColumn struct {
	// groups are the groups stacked in the column, from the top.
	groups []keymap.Group
	// keys is how far the descriptions start from the left of the column.
	keys int
	// width is how many cells the column takes.
	width int
}

// spacing is one way to lay out the columns of the help overlay.
type spacing struct {
	// columns is how many columns the groups fill.
	columns int
	// keys is how far the descriptions start from the keys, or 0 to start them 2 cells after
	// the widest key.
	keys int
	// gap is the space between columns.
	gap int
	// even makes every column as wide as the widest description of any group, as the 120x36
	// board spaces them.
	even bool
}

// arrangement is where the parts of the help overlay go.
type arrangement struct {
	// columns are the columns of keys, from the left.
	columns []keyColumn
	// footer holds the mouse line, wrapped to the box. The close hint ends the last line, which
	// is empty when the hint takes a line of its own.
	footer []string
	// box is the overlay, including its border.
	box layout.Rect
	// gap is the space between columns.
	gap int
}

// Help overlay geometry, from the help overlay board.
const (
	// insetLeft is how far the content starts from the box's left edge: the border and two
	// spaces.
	insetLeft = 3
	// insetRight is how far the content ends from the box's right edge: a space and the
	// border.
	insetRight = 2
	// topRows is the blank row between the top border and the group headings.
	topRows = 1
	// headRows is a group heading and the blank row under it.
	headRows = 2
	// groupGap is the blank row between groups stacked in one column.
	groupGap = 1
	// footerRows is the least the footer takes, the blank row above it included: the board
	// keeps one blank row above the mouse line.
	footerRows = 2
	// roomyKeys is how far the descriptions start from the keys on the board.
	roomyKeys = 10
	// roomyGap is the space between columns on the board.
	roomyGap = 3
	// keyGap is the space between the widest key and the descriptions in packed columns.
	keyGap = 2
	// packedGap is the space between packed columns.
	packedGap = 2
	// tightGap is the space between packed columns where the packed gap leaves them too wide.
	tightGap = 1
	// closeGap is the least space between the mouse line and the close hint.
	closeGap = 3
)

// fit fits the help overlay to an area. It takes the first spacing whose columns fit the
// area's width. It wraps the footer to the box and centers the box in the area. A box still
// wider or taller than the area is cut to it.
//
// Parameters:
//   - area: where to center the overlay.
//   - groups: the groups of keys.
//
// Returns:
//   - arrangement: where the parts of the overlay go.
func fit(area *layout.Rect, groups []keymap.Group) arrangement {
	room := area.Width - insetLeft - insetRight
	columns, gap := fitColumns(groups, room)
	content := min(columnsWidth(columns, gap), room)
	footer := wrapFooter(content)

	height := style.BorderCells + topRows + columnsHeight(columns) + max(footerRows, len(footer)+1)
	width := min(content+insetLeft+insetRight, area.Width)

	height = min(height, area.Height)

	return arrangement{
		columns: columns,
		footer:  footer,
		box: layout.Rect{
			Col: area.Col + (area.Width-width)/layout.Halves, Row: area.Row + (area.Height-height)/layout.Halves,
			Width: width, Height: height,
		},
		gap: gap,
	}
}

// fitColumns lays the groups out in columns with the first spacing that fits a width, or
// with the narrowest spacing when none does.
//
// Parameters:
//   - groups: the groups of keys.
//   - width: the width the columns may take.
//
// Returns:
//   - []keyColumn: the columns.
//   - int: the space between columns.
func fitColumns(groups []keymap.Group, width int) ([]keyColumn, int) {
	spacings := spacingsFor(len(groups))

	for _, each := range spacings {
		columns := columnsOf(groups, &each)
		if columnsWidth(columns, each.gap) <= width {
			return columns, each.gap
		}
	}

	narrowest := spacings[len(spacings)-1]

	return columnsOf(groups, &narrowest), narrowest.gap
}

// spacingsFor returns the ways to lay out the columns, from the roomiest:
//   - the board's spacing, with a column per group.
//   - packed columns, from one per group down to one. Each count of columns comes first with
//     the packed gap and then with the tight gap, so the compact layout's 78 cells keep a column
//     per group.
//
// Parameters:
//   - count: how many groups there are.
//
// Returns:
//   - []spacing: the spacings, in the order to try them.
func spacingsFor(count int) []spacing {
	spacings := make([]spacing, 0, 2*count+1)

	spacings = append(spacings, spacing{columns: count, keys: roomyKeys, gap: roomyGap, even: true})

	for columns := count; columns > 0; columns-- {
		spacings = append(spacings, spacing{columns: columns, keys: 0, gap: packedGap, even: false})

		if columns > 1 {
			spacings = append(spacings, spacing{columns: columns, keys: 0, gap: tightGap, even: false})
		}
	}

	return spacings
}

// columnsOf spreads the groups over the spacing's columns in order, filling the left columns
// first. Then it sizes each column.
//
// Parameters:
//   - groups: the groups of keys.
//   - spaced: how to lay the columns out.
//
// Returns:
//   - []keyColumn: the columns, from the left.
func columnsOf(groups []keymap.Group, spaced *spacing) []keyColumn {
	keys := spaced.keys
	if keys == 0 {
		keys = widestEntry(groups, func(entry *keymap.Entry) string { return entry.Caps }) + keyGap
	}

	columns := make([]keyColumn, 0, spaced.columns)
	for range spaced.columns {
		columns = append(columns, keyColumn{groups: nil, keys: keys, width: 0})
	}

	for i := range groups {
		at := i * spaced.columns / len(groups)

		columns[at].groups = append(columns[at].groups, groups[i])
	}

	for i := range columns {
		described := columns[i].groups
		if spaced.even {
			described = groups
		}

		columns[i].width = keys + widestEntry(described, func(entry *keymap.Entry) string { return entry.Text })
	}

	return columns
}

// widestEntry returns the width of the widest part of any entry in some groups.
//
// Parameters:
//   - groups: the groups.
//   - part: the part of an entry to measure, such as its caps.
//
// Returns:
//   - int: the width in cells, or 0 for no entries.
func widestEntry(groups []keymap.Group, part func(entry *keymap.Entry) string) int {
	widest := 0

	for i := range groups {
		for j := range groups[i].Entries {
			widest = max(widest, canvas.Width(part(&groups[i].Entries[j])))
		}
	}

	return widest
}

// columnsWidth returns how wide some columns are side by side.
//
// Parameters:
//   - columns: the columns.
//   - gap: the space between columns.
//
// Returns:
//   - int: the width in cells.
func columnsWidth(columns []keyColumn, gap int) int {
	width := gap * max(len(columns)-1, 0)

	for i := range columns {
		width += columns[i].width
	}

	return width
}

// columnsHeight returns how many rows the tallest column takes: a heading, a blank row and the
// keys of each group, with a blank row between groups.
//
// Parameters:
//   - columns: the columns.
//
// Returns:
//   - int: the height in rows.
func columnsHeight(columns []keyColumn) int {
	tallest := 0

	for i := range columns {
		height := groupGap * max(len(columns[i].groups)-1, 0)

		for j := range columns[i].groups {
			height += headRows + len(columns[i].groups[j].Entries)
		}

		tallest = max(tallest, height)
	}

	return tallest
}

// wrapFooter wraps the mouse line to a width between its parts, and adds an empty line for
// the close hint when the last line has no room for it.
//
// Parameters:
//   - width: the width of the footer.
//
// Returns:
//   - []string: the lines of the mouse line.
func wrapFooter(width int) []string {
	parts := mouse()
	lines := []string{parts[0]}

	for _, part := range parts[1:] {
		last := len(lines) - 1

		joined := lines[last] + style.Separator + part
		if canvas.Width(joined) <= width {
			lines[last] = joined
		} else {
			lines = append(lines, part)
		}
	}

	if canvas.Width(lines[len(lines)-1])+closeGap+canvas.Width(closeHint) > width {
		lines = append(lines, "")
	}

	return lines
}
