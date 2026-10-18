// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Grid is the cover grid of the Albums view or the Playlists view, which shows in place of its
// list while it is on. It browses the list's rows with the list's cursor, so the same row stays
// under the cursor when the view toggles, and enter and a act on it through the list's keys. Its
// keys and clicks return the pages of rows the cards in view miss, which the view asks its source
// for.
type Grid struct {
	// size is how many cards fit across and down the main panel, as Fit last measured it.
	size gridSize
	// top is the first visible card row. The grid scrolls it only as far as keeps the cursor's row
	// in view.
	top int
	// on reports whether the grid shows in place of the list.
	on bool
}

// gridSize is how many cards fit across and down a panel.
type gridSize struct {
	// cols is how many cards fit across.
	cols int
	// rows is how many card rows fit down.
	rows int
}

// Card geometry of the Albums grid, from the 120x36 grid board.
const (
	// cardWidth is the width of a card's art and of its text lines.
	cardWidth = 16
	// cardArtRows is the height of a card's art: square cells of half-block pixels.
	cardArtRows = 8
	// cardTextRows is the title, artist and year lines below the art.
	cardTextRows = 3
	// cardBoxWidth is the width of a card with the outline the cursor draws around it.
	cardBoxWidth = cardWidth + style.BorderCells
	// cardHeight is the height of a card with its outline. Card rows follow one another with no
	// blank row between them.
	cardHeight = cardArtRows + cardTextRows + style.BorderCells
	// cardGap is the blank column between two cards.
	cardGap = 1
)

// ViewToggleKey switches the Albums view or the Playlists view between the list and the grid, as
// the keymap binds it.
const ViewToggleKey = "v"

// NewGrid returns the grid, off, with one card in view until Fit measures the panel.
//
// Returns:
//   - Grid: the grid.
func NewGrid() Grid {
	return Grid{size: gridSize{cols: 1, rows: 1}, top: 0, on: false}
}

// Columns returns how many cards fit across the panel, as Fit last measured it.
//
// Returns:
//   - int: the cards across.
func (g *Grid) Columns() int {
	return g.size.cols
}

// Fit measures the main panel the grid draws in, after a resize or a layout change.
//
// Parameters:
//   - width: the width of the main panel, including its border.
//   - height: the height of the main panel, including its border.
func (g *Grid) Fit(width, height int) {
	g.size = gridSizeOf(width, height)
}

// Key handles a key press of the Albums view or the Playlists view. The view toggle key works in
// the list and in the grid. While the grid shows, the movement keys move the cursor across and
// down the cards, and the page keys move it by the card rows in view. Every other key, such as
// enter, a, esc and the source keys, is left to the list's keys, which act on the same cursor.
// Left and right move the cursor here rather than seek, so the grid's keys go before the seek
// keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - rows: the rows the list and the grid show.
//   - pos: the cursor the list and the grid share. The grid moves only its cursor.
//
// Returns:
//   - []int: the pages of rows missing around the cursor, which [paging.Window.Missing] has marked
//     in flight, or none.
//   - bool: whether the grid handled the key.
func (g *Grid) Key(key string, rows *paging.Window[sources.Album], pos *paging.Position) ([]int, bool) {
	if key == ViewToggleKey {
		return g.Toggle(rows, pos), true
	}

	if !g.on {
		return nil, false
	}

	length, _ := rows.Length()

	cursor, ok := gridMoved(pos.Cursor, length, g.size, key)
	if !ok {
		return nil, false
	}

	return g.Point(rows, pos, cursor), true
}

// On reports whether the grid shows in place of the list.
//
// Returns:
//   - bool: whether it does.
func (g *Grid) On() bool {
	return g.on
}

// Point puts the cursor on a card, as a click or a movement key picks it, keeping the card rows
// that show where they are as far as the card allows.
//
// Parameters:
//   - rows: the rows the grid shows.
//   - pos: the cursor the list and the grid share.
//   - index: the card.
//
// Returns:
//   - []int: the pages of rows missing around the card, or none.
func (g *Grid) Point(rows *paging.Window[sources.Album], pos *paging.Position, index int) []int {
	cardRows := paging.CardRows(rows.Bound(), g.size.cols)

	// The grid scrolls from the rows it drew, which kept the cursor in view.
	g.top = paging.Scrolled(g.top, pos.Cursor/g.size.cols, g.size.rows, cardRows)
	pos.Cursor = index
	g.top = paging.Scrolled(g.top, index/g.size.cols, g.size.rows, cardRows)

	return rows.Missing(index, g.Visible())
}

// Rewind scrolls the grid back to its first card row, as a new listing does.
func (g *Grid) Rewind() {
	g.top = 0
}

// Span returns which cards a panel shows: the first card of the first card row that keeps the
// cursor's row in view, and how many cards fit. It changes nothing.
//
// Parameters:
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//   - cursor: the card under the cursor.
//   - bound: how many cards there are, as [paging.Window.Bound] gives it.
//
// Returns:
//   - first: the first card in view.
//   - cards: how many cards fit.
//
//nolint:nonamedreturns // Same-type returns need names.
func (g *Grid) Span(width, height, cursor, bound int) (first, cards int) {
	size := gridSizeOf(width, height)
	rows := paging.CardRows(bound, size.cols)

	return paging.Scrolled(g.top, cursor/size.cols, size.rows, rows) * size.cols, size.cols * size.rows
}

// Toggle shows the grid in place of the list, or the list in place of the grid. The grid opens
// scrolled to the cursor's row.
//
// Parameters:
//   - rows: the rows the list and the grid show.
//   - pos: the cursor the list and the grid share.
//
// Returns:
//   - []int: the pages of rows the grid shows that are missing, or none.
func (g *Grid) Toggle(rows *paging.Window[sources.Album], pos *paging.Position) []int {
	g.on = !g.on
	if !g.on {
		return nil
	}

	g.top = paging.Scrolled(g.top, pos.Cursor/g.size.cols, g.size.rows, paging.CardRows(rows.Bound(), g.size.cols))

	return rows.Missing(pos.Cursor, g.Visible())
}

// Visible returns how many cards the grid shows at once, which the rows around the cursor are
// fetched for while it shows.
//
// Returns:
//   - int: the columns times the rows of cards.
func (g *Grid) Visible() int {
	return g.size.cols * g.size.rows
}

// gridSizeOf returns how many cards fit in a panel. Cards keep to the left, one column apart,
// and card rows keep to the top. At least one card fits either way, so moving and paging always
// have a step.
//
// Parameters:
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//
// Returns:
//   - gridSize: the columns and rows of cards.
func gridSizeOf(width, height int) gridSize {
	inside, rows := width-style.BorderCells, height-style.BorderCells

	return gridSize{
		cols: max((inside+cardGap)/(cardBoxWidth+cardGap), 1),
		rows: max(rows/cardHeight, 1),
	}
}

// gridMoved returns where the grid cursor goes for a movement key. Left and right step through
// the albums in reading order, wrapping from the end of one card row to the start of the next.
// Up and down keep the column. Down from a row whose column the next row does not reach goes to
// the last album. Up on the first row and down on the last row stay put.
//
// Parameters:
//   - cursor: the current cursor.
//   - count: how many albums the listing holds so far.
//   - size: the columns and rows of cards in view. Page up and page down move by its rows.
//   - key: the key press.
//
// Returns:
//   - int: the new cursor, from 0 to count-1, or 0 for an empty listing.
//   - bool: whether key is a movement key.
func gridMoved(cursor, count int, size gridSize, key string) (int, bool) {
	last := max(count-1, 0)
	at := max(min(cursor, last), 0)
	row, col, lastRow := at/size.cols, at%size.cols, last/size.cols

	switch key {
	case "h", keymap.Left:
		return max(at-1, 0), true
	case "l", keymap.Right:
		return min(at+1, last), true
	case "g", "home":
		return 0, true
	case "G", "end":
		return last, true
	case "k", keymap.Up:
		row = max(row-1, 0)
	case "j", keymap.Down:
		row = min(row+1, lastRow)
	case "pgup":
		row = max(row-size.rows, 0)
	case "pgdown":
		row = min(row+size.rows, lastRow)
	default:
		return at, false
	}

	return min(row*size.cols+col, last), true
}
