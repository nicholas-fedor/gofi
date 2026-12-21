// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
)

// Follow keeps the cursor's line in view after the lines change, unless a scrollbar or the wheel
// moved the window away from the cursor.
func (l *List) Follow() {
	lines, at := l.frame(l.rows)

	l.offset = l.top(len(lines), at, l.rows)
}

// ScrollTo shows the window that a press or a drag on the results' scrollbar selects, with the
// cursor kept on its result.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - bool: whether the scrollbar is the results'.
func (l *List) ScrollTo(to scrollbar.To) bool {
	if _, ok := to.ID.(listBar); !ok {
		return false
	}

	lines, _ := l.frame(to.Visible)
	l.hold(len(lines), to.First, to.Visible)

	return true
}

// Wheel scrolls the results 3 lines for a step of the wheel, and leaves the cursor on its result.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
func (l *List) Wheel(key string) {
	lines, at := l.frame(l.rows)

	l.hold(len(lines), l.top(len(lines), at, l.rows)+paging.WheelStep(key), l.rows)
}

// hold shows the window that starts at a line, within the lines there are, even when the cursor is
// outside it.
//
// Parameters:
//   - count: how many lines there are.
//   - first: the first line to show.
//   - visible: how many lines fit.
func (l *List) hold(count, first, visible int) {
	pos := paging.Position{Cursor: 0, Offset: l.offset, Free: l.free}
	pos.ScrollTo(first, visible, count)

	l.offset, l.free = pos.Offset, pos.Free
}

// reveal scrolls so that line at shows. When that line is the first row, it scrolls back to the
// top, so the first group's header shows with it.
//
// Parameters:
//   - lines: the lines of the results.
//   - at: the index of the line to show, or -1 for none.
func (l *List) reveal(lines []resultLine, at int) {
	l.free = false

	if at == slices.IndexFunc(lines, func(line resultLine) bool { return line.what == lineItem }) {
		l.offset = 0

		return
	}

	l.offset = l.top(len(lines), at, l.rows)
}

// top returns the first line a panel rows lines tall shows.
//
// A window a scrollbar or the wheel moved stays where it is, within the lines there are. Any other
// window shows the cursor's line, or starts at the top while no row has the cursor.
//
// Parameters:
//   - count: how many lines there are.
//   - at: the cursor's line, or -1 for none.
//   - rows: how many lines fit, or 0 or less when not known.
//
// Returns:
//   - int: the first line shown.
func (l *List) top(count, at, rows int) int {
	if rows <= 0 || (at <= 0 && !l.free) {
		return 0
	}

	pos := paging.Position{Cursor: at, Offset: l.offset, Free: l.free}

	return pos.Shown(rows, count)
}
