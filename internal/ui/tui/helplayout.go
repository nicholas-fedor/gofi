// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// helpColumn is one column of keys in the help overlay.
type helpColumn struct {
	// groups are the groups stacked in the column, from the top.
	groups []helpGroup
	// keys is how far the descriptions start from the left of the column.
	keys int
	// width is how many cells the column takes.
	width int
}

// helpSpacing is one way to lay out the columns of the help overlay.
type helpSpacing struct {
	// columns is how many columns the groups fill.
	columns int
	// keys is how far the descriptions start from the keys, or 0 to start them helpKeyGap cells
	// after the widest key.
	keys int
	// gap is the space between columns.
	gap int
	// even makes every column as wide as the widest description of any group, as the 120x36
	// board spaces them.
	even bool
}

// helpLayout is where the parts of the help overlay go.
type helpLayout struct {
	// columns are the columns of keys, from the left.
	columns []helpColumn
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
	// helpInsetLeft is how far the content starts from the box's left edge: the border and two
	// spaces.
	helpInsetLeft = 3
	// helpInsetRight is how far the content ends from the box's right edge: a space and the
	// border.
	helpInsetRight = 2
	// helpTopRows is the blank row between the top border and the group headings.
	helpTopRows = 1
	// helpHeadRows is a group heading and the blank row under it.
	helpHeadRows = 2
	// helpGroupGap is the blank row between groups stacked in one column.
	helpGroupGap = 1
	// helpFooterRows is the least the footer takes, the blank row above it included: the board
	// keeps one blank row above the mouse line.
	helpFooterRows = 2
	// helpRoomyKeys is how far the descriptions start from the keys on the board.
	helpRoomyKeys = 10
	// helpRoomyGap is the space between columns on the board.
	helpRoomyGap = 3
	// helpKeyGap is the space between the widest key and the descriptions in packed columns.
	helpKeyGap = 2
	// helpPackedGap is the space between packed columns.
	helpPackedGap = 2
	// helpTightGap is the space between packed columns where the packed gap leaves them too wide.
	helpTightGap = 1
	// helpCloseGap is the least space between the mouse line and the close hint.
	helpCloseGap = 3
)

// layoutHelp fits the help overlay to an area. It takes the first spacing whose columns fit the
// area's width, wraps the footer to the box, and centers the box in the area. A box still wider
// or taller than the area is cut to it.
//
// Parameters:
//   - area: where to center the overlay.
//   - groups: the groups of keys.
//
// Returns:
//   - helpLayout: where the parts of the overlay go.
func layoutHelp(area *layout.Rect, groups []helpGroup) helpLayout {
	room := area.Width - helpInsetLeft - helpInsetRight
	columns, gap := fitHelpColumns(groups, room)
	content := min(columnsWidth(columns, gap), room)
	footer := wrapHelpFooter(content)

	height := style.BorderCells + helpTopRows + columnsHeight(columns) + max(helpFooterRows, len(footer)+1)
	width := min(content+helpInsetLeft+helpInsetRight, area.Width)

	height = min(height, area.Height)

	return helpLayout{
		columns: columns,
		footer:  footer,
		box: layout.Rect{
			Col: area.Col + (area.Width-width)/layout.Halves, Row: area.Row + (area.Height-height)/layout.Halves,
			Width: width, Height: height,
		},
		gap: gap,
	}
}

// fitHelpColumns lays the groups out in columns with the first spacing that fits a width, or
// with the narrowest spacing when none does.
//
// Parameters:
//   - groups: the groups of keys.
//   - width: the width the columns may take.
//
// Returns:
//   - []helpColumn: the columns.
//   - int: the space between columns.
func fitHelpColumns(groups []helpGroup, width int) ([]helpColumn, int) {
	spacings := helpSpacings(len(groups))

	for _, spacing := range spacings {
		columns := helpColumns(groups, &spacing)
		if columnsWidth(columns, spacing.gap) <= width {
			return columns, spacing.gap
		}
	}

	narrowest := spacings[len(spacings)-1]

	return helpColumns(groups, &narrowest), narrowest.gap
}

// helpSpacings returns the ways to lay out the columns, from the roomiest: the board's spacing
// with a column per group, then packed columns, from one per group down to one, each count of
// columns with the packed gap first and then with the tight gap, so the compact layout's 78 cells
// keep a column per group.
//
// Parameters:
//   - count: how many groups there are.
//
// Returns:
//   - []helpSpacing: the spacings, in the order to try them.
func helpSpacings(count int) []helpSpacing {
	spacings := make([]helpSpacing, 0, 2*count+1)

	spacings = append(spacings, helpSpacing{columns: count, keys: helpRoomyKeys, gap: helpRoomyGap, even: true})

	for columns := count; columns > 0; columns-- {
		spacings = append(spacings, helpSpacing{columns: columns, keys: 0, gap: helpPackedGap, even: false})

		if columns > 1 {
			spacings = append(spacings, helpSpacing{columns: columns, keys: 0, gap: helpTightGap, even: false})
		}
	}

	return spacings
}

// helpColumns spreads the groups over the spacing's columns in order, filling the left columns
// first, and sizes each column.
//
// Parameters:
//   - groups: the groups of keys.
//   - spacing: how to lay the columns out.
//
// Returns:
//   - []helpColumn: the columns, from the left.
func helpColumns(groups []helpGroup, spacing *helpSpacing) []helpColumn {
	keys := spacing.keys
	if keys == 0 {
		keys = widestEntry(groups, func(entry *helpEntry) string { return entry.caps }) + helpKeyGap
	}

	columns := make([]helpColumn, 0, spacing.columns)
	for range spacing.columns {
		columns = append(columns, helpColumn{groups: nil, keys: keys, width: 0})
	}

	for i := range groups {
		at := i * spacing.columns / len(groups)

		columns[at].groups = append(columns[at].groups, groups[i])
	}

	for i := range columns {
		described := columns[i].groups
		if spacing.even {
			described = groups
		}

		columns[i].width = keys + widestEntry(described, func(entry *helpEntry) string { return entry.text })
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
func widestEntry(groups []helpGroup, part func(entry *helpEntry) string) int {
	widest := 0

	for i := range groups {
		for j := range groups[i].entries {
			widest = max(widest, canvas.Width(part(&groups[i].entries[j])))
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
func columnsWidth(columns []helpColumn, gap int) int {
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
func columnsHeight(columns []helpColumn) int {
	tallest := 0

	for i := range columns {
		height := helpGroupGap * max(len(columns[i].groups)-1, 0)

		for j := range columns[i].groups {
			height += helpHeadRows + len(columns[i].groups[j].entries)
		}

		tallest = max(tallest, height)
	}

	return tallest
}

// wrapHelpFooter wraps the mouse line to a width between its parts, and adds an empty line for
// the close hint when the last line has no room for it.
//
// Parameters:
//   - width: the width of the footer.
//
// Returns:
//   - []string: the lines of the mouse line.
func wrapHelpFooter(width int) []string {
	parts := helpMouse()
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

	if canvas.Width(lines[len(lines)-1])+helpCloseGap+canvas.Width(helpClose) > width {
		lines = append(lines, "")
	}

	return lines
}
