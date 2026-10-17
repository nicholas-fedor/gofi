// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// albumGrid is the cover grid of the Albums tab or the Playlists view, which shows in place of
// its list while it is on. It browses the list's rows with the list's cursor, so the same row
// stays under the cursor when the view toggles, and enter and a act on it through the list's keys.
type albumGrid struct {
	// fetch asks the listed source for pages of albums or playlists, which Missing has marked in
	// flight.
	fetch func(pages []int) tea.Cmd
	// size is how many cards fit across and down the main panel, as fit last measured it.
	size gridSize
	// top is the first visible card row. The grid scrolls it only as far as keeps the cursor's
	// row in view.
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
	// albumCardWidth is the width of a card's art and of its text lines.
	albumCardWidth = 16
	// albumCardArtRows is the height of a card's art: square cells of half-block pixels.
	albumCardArtRows = 8
	// albumCardTextRows is the title, artist and year lines below the art.
	albumCardTextRows = 3
	// albumCardBoxWidth is the width of a card with the outline the cursor draws around it.
	albumCardBoxWidth = albumCardWidth + style.BorderCells
	// albumCardHeight is the height of a card with its outline. Card rows follow one another with no
	// blank row between them.
	albumCardHeight = albumCardArtRows + albumCardTextRows + style.BorderCells
	// albumCardGap is the blank column between two cards.
	albumCardGap = 1
)

// viewToggleKey switches the Albums tab or the Playlists view between the list and the grid, as
// the keymap binds it.
const viewToggleKey = "v"

// newAlbumGrid returns the grid, off, with one card in view until fit measures the panel.
//
// Parameters:
//   - fetch: asks the active source for pages of albums, such as the half of the model's album
//     loading that turns page indexes into requests. The grid never calls it without a page.
//
// Returns:
//   - albumGrid: the grid.
func newAlbumGrid(fetch func(pages []int) tea.Cmd) albumGrid {
	return albumGrid{fetch: fetch, size: gridSize{cols: 1, rows: 1}, top: 0, on: false}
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
		cols: max((inside+albumCardGap)/(albumCardBoxWidth+albumCardGap), 1),
		rows: max(rows/albumCardHeight, 1),
	}
}

// fit measures the main panel the grid draws in, after a resize or a layout change.
//
// Parameters:
//   - width: the width of the main panel, including its border.
//   - height: the height of the main panel, including its border.
func (g *albumGrid) fit(width, height int) {
	g.size = gridSizeOf(width, height)
}

// key handles a key press of the Albums tab or the Playlists view. The view toggle key works in
// the list and in the grid. While the grid shows, the movement keys move the cursor across and
// down the cards, and the page keys move it by the card rows in view. Every other key, such as enter, a, esc and
// the source keys, is left to the list's keys, which act on the same cursor. Left and right
// move the cursor here rather than seek, so the grid's keys go before the seek keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - albums: the albums the list and the grid show.
//   - pos: the cursor the list and the grid share. The grid moves only its cursor.
//
// Returns:
//   - tea.Cmd: the command that fetches the pages missing around the cursor, or nil.
//   - bool: whether the grid handled the key.
func (g *albumGrid) key(key string, albums *paging.Window[sources.Album], pos *paging.Position) (tea.Cmd, bool) {
	if key == viewToggleKey {
		return g.toggle(albums, pos), true
	}

	if !g.on {
		return nil, false
	}

	length, _ := albums.Length()

	cursor, ok := gridMoved(pos.Cursor, length, g.size, key)
	if !ok {
		return nil, false
	}

	// The grid scrolls from the rows it drew, which kept the cursor in view.
	rows := paging.CardRows(albums.Bound(), g.size.cols)

	g.top = paging.Scrolled(g.top, pos.Cursor/g.size.cols, g.size.rows, rows)
	pos.Cursor = cursor
	g.top = paging.Scrolled(g.top, cursor/g.size.cols, g.size.rows, rows)

	return g.load(albums, cursor), true
}

// load fetches the pages missing around the cursor, which cover every card in view: the cursor
// is one of them, so none is further from it than the cards in view.
//
// Parameters:
//   - albums: the albums the grid shows.
//   - cursor: the album under the cursor.
//
// Returns:
//   - tea.Cmd: the fetch command, or nil when no page is missing.
func (g *albumGrid) load(albums *paging.Window[sources.Album], cursor int) tea.Cmd {
	pages := albums.Missing(cursor, g.visible())
	if len(pages) == 0 {
		return nil
	}

	return g.fetch(pages)
}

// point puts the cursor on a card that a click picked, keeping the card rows that show where
// they are.
//
// Parameters:
//   - albums: the albums the grid shows.
//   - pos: the cursor the list and the grid share.
//   - index: the card.
//
// Returns:
//   - tea.Cmd: the command that fetches the albums the grid shows, or nil.
func (g *albumGrid) point(albums *paging.Window[sources.Album], pos *paging.Position, index int) tea.Cmd {
	rows := paging.CardRows(albums.Bound(), g.size.cols)

	g.top = paging.Scrolled(g.top, pos.Cursor/g.size.cols, g.size.rows, rows)
	pos.Cursor = index
	g.top = paging.Scrolled(g.top, index/g.size.cols, g.size.rows, rows)

	return g.load(albums, index)
}

// toggle shows the grid in place of the list, or the list in place of the grid. The grid opens
// scrolled to the cursor's row and fetches the albums its cards show.
//
// Parameters:
//   - albums: the albums the list and the grid show.
//   - pos: the cursor the list and the grid share.
//
// Returns:
//   - tea.Cmd: the command that fetches the pages the grid shows, or nil.
func (g *albumGrid) toggle(albums *paging.Window[sources.Album], pos *paging.Position) tea.Cmd {
	g.on = !g.on
	if !g.on {
		return nil
	}

	g.top = paging.Scrolled(g.top, pos.Cursor/g.size.cols, g.size.rows, paging.CardRows(albums.Bound(), g.size.cols))

	return g.load(albums, pos.Cursor)
}

// visible returns how many cards the grid shows at once, which the albums around the cursor are
// fetched for while it shows.
//
// Returns:
//   - int: the columns times the rows of cards.
func (g *albumGrid) visible() int {
	return g.size.cols * g.size.rows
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
