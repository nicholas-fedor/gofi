// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// State is the cover grid of the Albums view or the Playlists view, which shows in place of its
// list while it is on. It browses the list's rows with the list's cursor. So the same row stays
// under the cursor when the view toggles, and enter and a act on it through the list's keys. Its
// keys and clicks return the pages of rows the cards in view miss. The view asks its source for
// them.
type State struct {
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

// The places of a row's cells that a card shows, which a row builder keeps.
const (
	// CellTitle is the album title's place.
	CellTitle = 0
	// CellArtist is the artist's place.
	CellArtist = 1
	// CellYear is the year's place.
	CellYear = 2
)

// New returns the grid, off, with one card in view until Fit measures the panel.
//
// Returns:
//   - Grid: the grid.
func New() State {
	return State{size: gridSize{cols: 1, rows: 1}, top: 0, on: false}
}

// Fit measures the main panel the grid draws in, after a resize or a layout change.
//
// Parameters:
//   - width: the width of the main panel, including its border.
//   - height: the height of the main panel, including its border.
func (g *State) Fit(width, height int) {
	g.size = gridSizeOf(width, height)
}

// Key handles a key press of the Albums view or the Playlists view. The view toggle key works in
// the list and in the grid. While the grid shows, the movement keys move the cursor across and
// down the cards. The page keys move it by the card rows in view. Every other key, such as
// enter, a, esc and the source keys, is left to the list's keys, which act on the same cursor.
// Left and right move the cursor here rather than seek, so the grid's keys go before the seek
// keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - rows: the rows the list and the grid show, whose cursor the list and the grid share.
//
// Returns:
//   - bool: whether the grid handled the key. The caller then loads the rows the grid or the list
//     may now show.
func (g *State) Key(key string, rows *list.List[catalog.Album]) bool {
	if key == keymap.ViewToggle {
		g.Toggle(rows)

		return true
	}

	if !g.on {
		return false
	}

	length, _ := rows.Length()

	cursor, ok := gridMoved(rows.Cursor(), length, g.size, key)
	if !ok {
		return false
	}

	g.Point(rows, cursor)

	return true
}

// On reports whether the grid shows in place of the list.
//
// Returns:
//   - bool: whether it does.
func (g *State) On() bool {
	return g.on
}

// Point puts the cursor on a card, as a click or a movement key picks it. It keeps the card rows
// that show where they are, as far as the card allows.
//
// Parameters:
//   - rows: the rows the grid shows, whose cursor the list and the grid share.
//   - index: the card.
func (g *State) Point(rows *list.List[catalog.Album], index int) {
	cardRows := paging.CardRows(rows.Bound(), g.size.cols)

	// The grid scrolls from the rows it drew, which kept the cursor in view.
	g.top = paging.Scrolled(g.top, rows.Cursor()/g.size.cols, g.size.rows, cardRows)
	rows.Point(index)

	g.top = paging.Scrolled(g.top, index/g.size.cols, g.size.rows, cardRows)
}

// Rewind scrolls the grid back to its first card row, as a new listing does.
func (g *State) Rewind() {
	g.top = 0
}

// Size returns how many cards fit across and down the panel, as Fit last measured it.
//
// Returns:
//   - cols: the cards across.
//   - rows: the card rows down.
//
//nolint:nonamedreturns // Same-type returns need names.
func (g *State) Size() (cols, rows int) {
	return g.size.cols, g.size.rows
}

// Span returns which cards a panel shows: the first card of the first card row that keeps the
// cursor's row in view, and how many cards fit. It changes nothing.
//
// Parameters:
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//   - cursor: the card under the cursor.
//   - bound: how many cards there are, as [catalog.Window.Bound] gives it.
//
// Returns:
//   - first: the first card in view.
//   - cards: how many cards fit.
//
//nolint:nonamedreturns // Same-type returns need names.
func (g *State) Span(width, height, cursor, bound int) (first, cards int) {
	size := gridSizeOf(width, height)
	rows := paging.CardRows(bound, size.cols)

	return paging.Scrolled(g.top, cursor/size.cols, size.rows, rows) * size.cols, size.cols * size.rows
}

// Toggle shows the grid in place of the list, or the list in place of the grid. The grid opens
// scrolled to the cursor's row.
//
// Parameters:
//   - rows: the rows the list and the grid show, whose cursor the list and the grid share.
func (g *State) Toggle(rows *list.List[catalog.Album]) {
	g.on = !g.on
	if !g.on {
		return
	}

	g.top = paging.Scrolled(g.top, rows.Cursor()/g.size.cols, g.size.rows, paging.CardRows(rows.Bound(), g.size.cols))
}

// Visible returns how many cards the grid shows at once, which the rows around the cursor are
// fetched for while it shows.
//
// Returns:
//   - int: the columns times the rows of cards.
func (g *State) Visible() int {
	return g.size.cols * g.size.rows
}

// shown returns the rows of the cards a panel shows, as Span lays them out.
//
// A card whose row is still loading is left out.
//
// Parameters:
//   - rows: the rows the grid shows.
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//
// Returns:
//   - []catalog.Album: the loaded rows in view, in order.
func (g *State) shown(rows *list.List[catalog.Album], width, height int) []catalog.Album {
	first, cards := g.Span(width, height, rows.Cursor(), rows.Bound())
	shown := make([]catalog.Album, 0, cards)

	for i := first; i < first+cards; i++ {
		if row, ok := rows.Row(i); ok {
			shown = append(shown, row)
		}
	}

	return shown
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
	case keymap.ListLeft, keymap.Left:
		return max(at-1, 0), true
	case keymap.ListRight, keymap.Right:
		return min(at+1, last), true
	case keymap.ListTop, keymap.Home:
		return 0, true
	case keymap.ListBottom, keymap.End:
		return last, true
	case keymap.ListUp, keymap.Up:
		row = max(row-1, 0)
	case keymap.ListDown, keymap.Down:
		row = min(row+1, lastRow)
	case keymap.PageUp:
		row = max(row-size.rows, 0)
	case keymap.PageDown:
		row = min(row+size.rows, lastRow)
	default:
		return at, false
	}

	return min(row*size.cols+col, last), true
}
