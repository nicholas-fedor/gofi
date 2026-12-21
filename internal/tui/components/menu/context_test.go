// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// trackMenu returns a context menu open on a track at a cell, with three actions and one place.
//
// Parameters:
//   - col: the pointer's column.
//   - row: the pointer's row.
//
// Returns:
//   - *Context: the menu.
func trackMenu(col, row int) *Context {
	menu := &Context{}
	menu.Open("Teardrop", []ContextItem{
		{Ask: nil, Label: "Play", Key: keymap.Enter},
		{Ask: nil, Label: "Add to queue", Key: keymap.Add},
		{Ask: nil, Label: "Add to playlist…", Key: keymap.AddTo},
	}, []ContextItem{{Ask: "album", Label: "Go to album", Key: ""}}, col, row)

	return menu
}

// drawnMenu draws a menu on a blank canvas and returns its plain rows.
//
// Parameters:
//   - t: the test.
//   - menu: the menu.
//   - area: what the menu stays within, the whole canvas.
//
// Returns:
//   - []string: the rows.
func drawnMenu(t *testing.T, menu *Context, area layout.Rect) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(area.Width, area.Height, pal.Base)
	menu.Draw(cv, &area, pal)

	return strings.Split(cv.Plain(), "\n")
}

// TestContextOpen covers a menu opening with its cursor on the first entry, a menu with no entries
// not opening, and the zones it has while it shows.
func TestContextOpen(t *testing.T) {
	t.Parallel()

	menu := trackMenu(2, 1)
	require.True(t, menu.Showing())
	assert.Equal(t, 0, menu.cursor)
	assert.Equal(t, 3, menu.rule, "the rule shows above the first place")
	assert.True(t, menu.Holds(contextZone{Index: 1}))
	assert.True(t, menu.Holds(contextBoxZone{}))
	assert.False(t, menu.Holds("row"))

	menu.Close()
	assert.False(t, menu.Showing())
	assert.False(t, menu.Holds(contextZone{Index: 1}), "a closed menu holds no zone")

	empty := &Context{}
	empty.Open("Nothing", nil, nil, 0, 0)
	assert.False(t, empty.Showing())

	actions := &Context{}
	actions.Open("Actions", []ContextItem{{Ask: nil, Label: "Play", Key: keymap.Enter}}, nil, 0, 0)
	assert.Zero(t, actions.rule, "no rule without places")
}

// TestContextKey covers the keys of an open menu: the list keys move the cursor, enter chooses the
// entry under it and closes the menu, esc closes it, and every other key is taken.
func TestContextKey(t *testing.T) {
	t.Parallel()

	menu := trackMenu(2, 1)

	_, chosen := menu.Key(keymap.Down)
	require.False(t, chosen)
	assert.Equal(t, 1, menu.cursor)

	_, chosen = menu.Key("x")
	assert.False(t, chosen)
	assert.True(t, menu.Showing(), "another key leaves the menu open")

	item, chosen := menu.Key(keymap.Enter)
	require.True(t, chosen)
	assert.Equal(t, "Add to queue", item.Label)
	assert.False(t, menu.Showing())

	menu = trackMenu(2, 1)
	_, chosen = menu.Key(keymap.Esc)
	assert.False(t, chosen)
	assert.False(t, menu.Showing())
}

// TestContextClick covers a click on an entry choosing it, a click elsewhere choosing nothing, and
// the wheel moving the cursor.
func TestContextClick(t *testing.T) {
	t.Parallel()

	menu := trackMenu(2, 1)

	menu.Scroll(keymap.Down)
	assert.Equal(t, 1, menu.cursor)

	_, chosen := menu.Click(contextBoxZone{})
	assert.False(t, chosen)

	_, chosen = menu.Click(contextZone{Index: 9})
	assert.False(t, chosen, "no entry there")

	item, chosen := menu.Click(contextZone{Index: 3})
	require.True(t, chosen)
	assert.Equal(t, "album", item.Ask)
	assert.False(t, menu.Showing())
}

// TestContextSub covers an entry that opens a sub menu: choosing it shows the sub menu's title and
// entries at the same pointer, with the cursor on the first and no rule, and chooses nothing.
//
// An entry of the sub menu is then chosen as any entry is.
func TestContextSub(t *testing.T) {
	t.Parallel()

	var menu Context

	sub := Sub{Title: "Sleep timer", Entries: []ContextItem{
		{Ask: "15", Label: "15 min", Key: ""}, {Ask: "end", Label: "End of track", Key: ""},
	}}
	menu.Open("Angel", []ContextItem{{Ask: nil, Label: "Pause", Key: "space"}, {Ask: sub, Label: "Sleep timer…", Key: ""}},
		[]ContextItem{{Ask: nil, Label: "Open Queue", Key: "5"}}, 7, 9)

	_, chosen := menu.Click(contextZone{Index: 1})
	require.False(t, chosen, "the sub menu opens in its place")
	assert.True(t, menu.Showing())
	assert.Equal(t, "Sleep timer", menu.title)
	assert.Equal(t, sub.Entries, menu.items)
	assert.Equal(t, [2]int{7, 9}, [2]int{menu.col, menu.row}, "at the same pointer")
	assert.Zero(t, menu.cursor)
	assert.Zero(t, menu.rule)

	menu.Scroll(keymap.Down)

	item, chosen := menu.Key(keymap.Enter)
	require.True(t, chosen)
	assert.Equal(t, "end", item.Ask)
	assert.False(t, menu.Showing())
}

// TestContextDraw covers where an open menu draws and how wide it is:
//   - below the pointer and right of it. It is as wide as its widest label, two spaces, and its
//     widest key need. Its title is in the top border and a rule is above its places.
//   - up where it would cross the area's bottom, and left where it would cross its right edge.
//   - as wide as its title needs when that is wider.
//   - nothing while it is closed.
func TestContextDraw(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 12}

	rows := drawnMenu(t, trackMenu(2, 1), area)
	assert.Equal(t, []string{
		"  ╭─ Teardrop ──────────────╮",
		"  │ Play              enter │",
		"  │ Add to queue          a │",
		"  │ Add to playlist…      P │",
		"  │─────────────────────────│",
		"  │ Go to album             │",
		"  ╰─────────────────────────╯",
	}, trimmed(rows[2:9]))

	rows = drawnMenu(t, trackMenu(30, 10), area)
	assert.Equal(t, "    ╭─ Teardrop ──────────────╮", strings.TrimRight(rows[3], " "), "up and left")
	assert.Equal(t, "    ╰─────────────────────────╯", strings.TrimRight(rows[9], " "), "a row above the pointer")

	titled := &Context{}
	titled.Open("Midnight in a Perfect World", []ContextItem{{Ask: nil, Label: "Play", Key: ""}}, nil, 0, 0)
	rows = drawnMenu(t, titled, area)
	assert.Equal(t, "╭─ Midnight in a Perfect World ─╮", strings.TrimRight(rows[1], " "))

	closed := trackMenu(2, 1)
	closed.Close()
	assert.Equal(t, strings.Repeat(" ", area.Width), drawnMenu(t, closed, area)[2])
}

// trimmed returns rows without their trailing spaces.
//
// Parameters:
//   - rows: the rows.
//
// Returns:
//   - []string: the rows, trimmed.
func trimmed(rows []string) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, strings.TrimRight(row, " "))
	}

	return out
}

// TestContextHover covers the pointer over the open menu: the entry under it takes the cursor, and
// a zone that is no entry of the menu, or a closed menu, leaves the cursor where it is.
func TestContextHover(t *testing.T) {
	t.Parallel()

	menu := trackMenu(2, 1)

	menu.Hover(contextZone{Index: 2})
	assert.Equal(t, 2, menu.cursor)

	for _, tag := range []any{contextBoxZone{}, contextZone{Index: 9}, contextZone{Index: -1}, "row", nil} {
		menu.Hover(tag)
		assert.Equal(t, 2, menu.cursor, "%v", tag)
	}

	menu.Close()
	menu.Hover(contextZone{Index: 0})
	assert.Equal(t, 2, menu.cursor, "a closed menu follows nothing")
}
