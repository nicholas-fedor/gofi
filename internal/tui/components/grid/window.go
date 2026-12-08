// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"math"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// gridBar names the scrollbar of a grid in its [scrollbar.Zone].
type gridBar struct{}

// ScrollTo shows the card rows from the one nearest the row a press or a drag on the grid's
// scrollbar scrolls to. The cursor stays on its card.
//
// Parameters:
//   - to: the window, in rows of the panel.
//   - rows: the rows the grid shows.
//
// Returns:
//   - bool: whether the scrollbar is the grid's. The caller then loads the rows the grid may now
//     show.
func (g *State) ScrollTo(to scrollbar.To, rows *list.List[catalog.Album]) bool {
	if _, ok := to.ID.(gridBar); !ok || !g.on {
		return false
	}

	g.hold(int(math.Round(float64(to.First)/cardHeight)), rows)

	return true
}

// Wheel scrolls the grid a card row for a step of the wheel, and leaves the cursor on its card.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//   - rows: the rows the grid shows.
func (g *State) Wheel(key string, rows *list.List[catalog.Album]) {
	top := g.shownTop(g.size, rows.Cursor(), rows.Bound())

	switch key {
	case keymap.Up:
		g.hold(top-1, rows)
	case keymap.Down:
		g.hold(top+1, rows)
	default:
		// Only up and down scroll the card rows.
	}
}

// hold shows the card rows from one card row, within the card rows there are, even when they do
// not show the cursor. It scrolls the rows' own window to the first card shown, which makes the
// rows load around the cards in view and not around the cursor.
//
// Parameters:
//   - top: the first card row to show.
//   - rows: the rows the grid shows.
func (g *State) hold(top int, rows *list.List[catalog.Album]) {
	g.top = max(min(top, paging.CardRows(rows.Bound(), g.size.cols)-g.size.rows), 0)
	g.free = true

	rows.ScrollTo(g.top*g.size.cols, g.Visible())
}

// shownTop returns the first card row a grid of a size shows. A window a scrollbar or the wheel
// moved stays where it is, within the card rows there are. Any other window shows the cursor's
// row.
//
// Parameters:
//   - size: the columns and rows of cards in view.
//   - cursor: the card under the cursor.
//   - bound: how many cards there are, as [catalog.Window.Bound] gives it.
//
// Returns:
//   - int: the first card row in view.
func (g *State) shownTop(size gridSize, cursor, bound int) int {
	cardRows := paging.CardRows(bound, size.cols)
	if g.free {
		return max(min(g.top, cardRows-size.rows), 0)
	}

	return paging.Scrolled(g.top, cursor/size.cols, size.rows, cardRows)
}
