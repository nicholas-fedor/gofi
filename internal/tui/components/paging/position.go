// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Position is the cursor and scroll position of one list.
type Position struct {
	// Cursor is the highlighted row.
	Cursor int
	// Offset is the first visible row.
	Offset int
	// Free reports whether a scrollbar or the wheel moved the window away from the cursor, so the
	// window need not show it. The next move of the cursor brings the cursor back into view.
	Free bool
}

// wheelRows is how many rows a step of the wheel scrolls a list.
const wheelRows = 3

// Fit keeps the window within the rows a panel of visible rows shows, as after a resize. A free
// window stays where it is, and any other window shows the cursor.
//
// Parameters:
//   - visible: how many rows show.
//   - count: how many rows there are.
func (p *Position) Fit(visible, count int) {
	p.Offset = p.Shown(visible, count)
}

// Point puts the cursor on a row that a click picked and leaves the rows that show where they are.
//
// Parameters:
//   - index: the row.
//   - rows: how many rows show.
//   - count: how many rows there are.
func (p *Position) Point(index, rows, count int) {
	p.Offset = p.Shown(rows, count)
	p.Cursor = index
	p.Show(rows, count)
}

// ScrollTo shows the window that starts at first, as a scrollbar asks. The cursor stays on its
// row, which may then lie outside the window.
//
// Parameters:
//   - first: the first row to show, which is kept within the rows of the list.
//   - visible: how many rows show.
//   - count: how many rows the list has.
func (p *Position) ScrollTo(first, visible, count int) {
	if visible <= 0 {
		return
	}

	p.Offset = max(min(first, count-visible), 0)
	p.Free = true
}

// Show scrolls the window to show the cursor, after a key or a click moved it.
//
// Parameters:
//   - visible: how many rows show.
//   - count: how many rows there are.
func (p *Position) Show(visible, count int) {
	p.Free = false
	p.Offset = Scrolled(p.Offset, p.Cursor, visible, count)
}

// Shown returns the first row a panel of visible rows shows. A free window stays where it is,
// within the rows there are, and any other window scrolls to show the cursor.
//
// Parameters:
//   - visible: how many rows show.
//   - count: how many rows there are.
//
// Returns:
//   - int: the first visible row.
func (p *Position) Shown(visible, count int) int {
	if !p.Free {
		return Scrolled(p.Offset, p.Cursor, visible, count)
	}

	return max(min(p.Offset, count-visible), 0)
}

// Wheel scrolls the window 3 rows for a step of the wheel, and leaves the cursor on its row.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//   - visible: how many rows show.
//   - count: how many rows there are.
func (p *Position) Wheel(key string, visible, count int) {
	p.ScrollTo(p.Shown(visible, count)+WheelStep(key), visible, count)
}

// WheelStep returns how many rows a step of the wheel scrolls a list: 3 down for a step down and 3
// up for a step up.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - int: the rows, negative for up, or 0 for another key.
func WheelStep(key string) int {
	switch key {
	case keymap.Up:
		return -wheelRows
	case keymap.Down:
		return wheelRows
	default:
		return 0
	}
}

// Scrolled returns the first visible row that keeps cursor in view. It leaves no blank rows
// below the last row while the rows fill the view, so a view that grew shows as many rows as fit.
//
// Parameters:
//   - offset: the current first visible row.
//   - cursor: the highlighted row.
//   - visible: how many rows fit.
//   - count: how many rows there are.
//
// Returns:
//   - int: the new first visible row.
func Scrolled(offset, cursor, visible, count int) int {
	switch {
	case visible <= 0:
		return 0
	case cursor < offset:
		offset = cursor
	case cursor >= offset+visible:
		offset = cursor - visible + 1
	default:
		// The cursor is in view.
	}

	return max(min(offset, count-visible), 0)
}

// CardRows returns how many rows of a grid count cards fill, cols to a row.
//
// Parameters:
//   - count: how many cards there are, up to [math.MaxInt] for no bound.
//   - cols: how many cards a row holds.
//
// Returns:
//   - int: the rows, the last one perhaps part full.
func CardRows(count, cols int) int {
	if count <= 0 || cols <= 0 {
		return 0
	}

	// Counting from the last card cannot overflow, even for no bound.
	return (count-1)/cols + 1
}

// Moved returns where a list cursor goes for a movement key.
//
// Parameters:
//   - cursor: the current cursor.
//   - count: how many rows the list has.
//   - page: how many rows page up and page down move.
//   - key: the key press. Other keys keep the cursor where it is, within the list.
//
// Returns:
//   - int: the new cursor, from 0 to count-1, or 0 for an empty list.
func Moved(cursor, count, page int, key string) int {
	switch key {
	case keymap.ListDown, keymap.Down:
		cursor++
	case keymap.ListUp, keymap.Up:
		cursor--
	case keymap.ListTop, keymap.Home:
		cursor = 0
	case keymap.ListBottom, keymap.End:
		cursor = count
	case keymap.PageDown:
		cursor += page
	case keymap.PageUp:
		cursor -= page
	default:
		// Other keys only clamp the cursor.
	}

	return max(min(cursor, count-1), 0)
}

// Moves reports whether a key moves the cursor. It asks Moved where the key takes the
// middle row of a three-row list. Every key Moved handles leaves that row and every other key
// stays on it, which makes the two agree on the list keys.
//
// Parameters:
//   - key: the key press, as bubbletea's KeyPressMsg.String names it.
//
// Returns:
//   - bool: whether the key is a list key.
func Moves(key string) bool {
	const middle, rows, page = 1, 3, 1

	return Moved(middle, rows, page, key) != middle
}

// CountText formats how many rows a listing holds, such as "1,046", or "500+" while more rows
// may follow the 500 loaded so far.
//
// Parameters:
//   - win: the listing.
//
// Returns:
//   - string: the count, or "" while nothing has loaded.
func CountText[T any](win *catalog.Window[T]) string {
	length, more := win.Length()

	switch {
	case !more:
		return format.Thousands(length)
	case length == 0:
		return ""
	default:
		return format.Thousands(length) + "+"
	}
}

// RangeText describes the visible rows as "1–13 of 1,046". Rows past the known ones are left
// out of the range.
//
// Parameters:
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - length: how many rows are known.
//   - count: the listing's count, as CountText formats it.
//
// Returns:
//   - string: the range, or "" when no rows are known.
func RangeText(first, visible, length int, count string) string {
	if length == 0 {
		return ""
	}

	last := min(first+visible, length)

	return fmt.Sprintf("%s–%s of %s", format.Thousands(first+1), format.Thousands(last), count)
}
