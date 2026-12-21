// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// ContextItem is one entry of a context menu, with its label, the key that does the same, and what
// choosing it asks the TUI for.
type ContextItem struct {
	// Ask is the message the TUI gets when the entry is chosen, or nil when choosing it presses the
	// entry's key.
	Ask tea.Msg
	// Label names the entry, such as Play.
	Label string
	// Key is the key that does what the entry does, shown at the entry's right, or "".
	Key string
}

// Sub is a menu that an entry opens in its menu's place, such as a sleep timer's choices. It goes
// in the entry's Ask, and choosing the entry shows the sub menu's entries rather than choosing it.
type Sub struct {
	// Title names the sub menu in its top border.
	Title string
	// Entries are its entries, the default first.
	Entries []ContextItem
}

// contextZone is an entry of an open context menu, which a click chooses.
type contextZone struct {
	// Index is the entry's place in the menu.
	Index int
}

// contextBoxZone is the box of an open context menu, between and around its entries.
type contextBoxZone struct{}

// Context is the menu a right click opens at the pointer for the thing under it.
//
// Its title in the top border names that thing, and it lists the actions first. The places they go
// to follow below a rule. The first entry is the default, in bold, and the cursor starts on it.
type Context struct {
	// title names what the menu acts on.
	title string
	// items are the entries, with the actions before the places.
	items []ContextItem
	// rule is the first place's entry, or 0 for no rule that the rule shows above.
	rule int
	// cursor is the entry under the cursor.
	cursor int
	// col is the pointer's column, which the menu opens from.
	col int
	// row is the pointer's row, which the menu opens below or above.
	row int
	// open reports whether the menu shows.
	open bool
}

// contextTitleChrome is how many cells of a context menu's top border are no part of its title.
// Those are the corners, a rule cell after the left corner, a space each side of the title, and at
// least one rule cell before the right corner.
const contextTitleChrome = 6

// Click acts on a click on the open menu, which chooses an entry.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - ContextItem: the entry chosen.
//   - bool: whether the click chose one, which closes the menu.
func (c *Context) Click(tag any) (ContextItem, bool) {
	zone, ok := tag.(contextZone)
	if !ok {
		return ContextItem{}, false
	}

	return c.choose(zone.Index)
}

// Close closes the menu.
func (c *Context) Close() {
	c.open = false
}

// Draw draws the open menu within area.
//
// Its top-left corner sits one row below the pointer, at the pointer's column.
//
// It opens up where it would cross the area's bottom. Its bottom border is then one row above the
// pointer. It opens left where it would cross the area's right edge, so that its right border is on
// the pointer's column.
//
// It is as wide as its widest entry needs, and as its title needs, within the area. An area too
// short for every entry shows the ones around the cursor.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the menu stays within, such as the inside of the main panel.
//   - pal: the styles to draw with.
func (c *Context) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	if !c.open {
		return
	}

	geometry := c.layout(pal)
	ruled := min(c.rule, 1)
	width := max(c.content()+PlainChrome, canvas.Width(c.title)+contextTitleChrome)

	width = min(width, area.Width)

	height := min(len(c.items)+ruled+style.BorderCells, area.Height)

	if width <= PlainChrome || height <= style.BorderCells+ruled {
		return
	}

	box := layout.Rect{Col: c.col, Row: c.row + 1, Width: width, Height: height}

	if box.Row+box.Height > area.Row+area.Height {
		box.Row = c.row - box.Height
	}

	if box.Col+box.Width > area.Col+area.Width {
		box.Col = c.col - box.Width + 1
	}

	box.Row = min(max(box.Row, area.Row), area.Row+area.Height-box.Height)
	box.Col = min(max(box.Col, area.Col), area.Col+area.Width-box.Width)

	drawBox(cv, &box, &geometry, pal)

	title := canvas.Fit(c.title, box.Width-contextTitleChrome)
	cv.Text(box.Col+layout.Margin, box.Row, " "+title+" ", pal.Style(theme.Accent, theme.Surface, true), -1)
}

// Holds reports whether a zone is an entry of the open menu or the box around them.
//
// Parameters:
//   - tag: the zone's tag.
//
// Returns:
//   - bool: whether it is.
func (c *Context) Holds(tag any) bool {
	switch tag.(type) {
	case contextZone, contextBoxZone:
		return c.open
	default:
		return false
	}
}

// Hover puts the cursor on the entry the pointer is over, so the entry a click would choose shows
// highlighted. A zone that is no entry of the menu leaves the cursor where it is.
//
// Parameters:
//   - tag: the tag of the zone under the pointer, or nil for none.
func (c *Context) Hover(tag any) {
	if zone, ok := tag.(contextZone); ok && c.open && zone.Index >= 0 && zone.Index < len(c.items) {
		c.cursor = zone.Index
	}
}

// Key acts on a key press while the menu is open, which takes every key. The list keys move the
// cursor, enter chooses the entry under it, and esc closes the menu.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - ContextItem: the entry chosen.
//   - bool: whether the key chose one, which closes the menu.
func (c *Context) Key(key string) (ContextItem, bool) {
	switch {
	case key == keymap.Enter:
		return c.choose(c.cursor)
	case key == keymap.Esc:
		c.Close()
	case paging.Moves(key):
		c.cursor = paging.Moved(c.cursor, len(c.items), len(c.items), key)
	default:
		// The menu takes every other key and does nothing with it.
	}

	return ContextItem{}, false
}

// Open opens the menu at the pointer. A menu with no entries does not open.
//
// Parameters:
//   - title: what the menu acts on, such as a track's title.
//   - actions: the entries that act on it, the default first.
//   - places: the entries that go somewhere from it, below a rule.
//   - col: the pointer's column.
//   - row: the pointer's row.
func (c *Context) Open(title string, actions, places []ContextItem, col, row int) {
	c.title, c.items = title, append(slices.Clone(actions), places...)
	c.cursor, c.col, c.row, c.open = 0, col, row, len(c.items) > 0

	c.rule = 0
	if len(actions) > 0 && len(places) > 0 {
		c.rule = len(actions)
	}
}

// Scroll moves the cursor a step of the wheel.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
func (c *Context) Scroll(key string) {
	c.cursor = paging.Moved(c.cursor, len(c.items), len(c.items), key)
}

// Showing reports whether the menu is open.
//
// Returns:
//   - bool: whether it is.
func (c *Context) Showing() bool {
	return c.open
}

// choose closes the menu and returns the entry at a place. An entry that opens a [Sub] opens it
// at the same pointer instead, and none is chosen.
//
// Parameters:
//   - at: the entry's place.
//
// Returns:
//   - ContextItem: the entry.
//   - bool: whether an entry is at the place.
func (c *Context) choose(at int) (ContextItem, bool) {
	if at < 0 || at >= len(c.items) {
		return ContextItem{}, false
	}

	if sub, ok := c.items[at].Ask.(Sub); ok {
		c.Open(sub.Title, sub.Entries, nil, c.col, c.row)

		return ContextItem{}, false
	}

	c.Close()

	return c.items[at], true
}

// content returns how many cells the menu's entries need inside its border and its side spaces.
// That is the widest label and, when any entry has a key, two spaces and the widest key. The keys
// are then aligned at the right.
//
// Returns:
//   - int: the width.
func (c *Context) content() int {
	labels, keys := 0, 0

	for i := range c.items {
		labels = max(labels, canvas.Width(c.items[i].Label))
		keys = max(keys, canvas.Width(c.items[i].Key))
	}

	if keys == 0 {
		return labels
	}

	return labels + LabelGap + keys
}

// layout returns the menu's entries as its box draws them. Each label is in text, the first in
// bold, and its key is in text-dim at the right.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - Layout: the layout.
func (c *Context) layout(pal *style.Palette) Layout {
	rows := make([]Row, 0, len(c.items))

	for i, item := range c.items {
		rows = append(rows, Row{
			Mark: "", Name: item.Label, Label: item.Key, MarkStyle: canvas.Style{},
			NameStyle:  pal.Style(theme.Text, theme.Surface, i == 0),
			LabelStyle: pal.Style(theme.TextDim, theme.Surface, false),
		})
	}

	return Layout{
		BoxTag: contextBoxZone{}, ItemTag: func(index int) any { return contextZone{Index: index} }, Rows: rows,
		Cursor: c.cursor, Inset: PlainInset, Chrome: PlainChrome, End: 0, LabelCells: 0, Rule: c.rule,
	}
}
