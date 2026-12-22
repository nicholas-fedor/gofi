// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// texts returns the texts of a panel's pickers.
//
// Parameters:
//   - menus: the pickers.
//
// Returns:
//   - []string: the texts, in order.
func texts(menus []style.Segment) []string {
	all := make([]string, 0, len(menus))
	for _, seg := range menus {
		all = append(all, seg.Text)
	}

	return all
}

// TestBarKey covers the keys of an open menu:
//   - the list keys move the cursor, kept within the entries.
//   - enter closes the menu and chooses the entry under the cursor, or none past the entries.
//   - esc closes the menu, and the other menu's key does nothing.
//   - the quit keys are left to the caller, and every other key does nothing.
func TestBarKey(t *testing.T) {
	t.Parallel()

	// tests lists the menu open, the keys pressed, and what the last one leaves.
	tests := []struct {
		name   string
		keys   []string
		open   which
		menu   which
		at     int
		cursor int
		took   bool
	}{
		{name: "down", open: sourcePicker, keys: []string{keymap.Down, keymap.ListDown}, menu: sourcePicker, at: -1, cursor: 2, took: true},
		{name: "kept within", open: sortPicker, keys: []string{keymap.Down, keymap.Down, keymap.Down, keymap.Down}, menu: sortPicker, at: -1, cursor: 2, took: true},
		{name: "up at the top", open: sourcePicker, keys: []string{keymap.Up, keymap.ListUp}, menu: sourcePicker, at: -1, cursor: 0, took: true},
		{name: "enter", open: sortPicker, keys: []string{keymap.Down, keymap.Enter}, menu: noPicker, at: 1, cursor: 1, took: true},
		{name: "esc", open: sourcePicker, keys: []string{keymap.Esc}, menu: noPicker, at: -1, cursor: 0, took: true},
		{name: "own key", open: sourcePicker, keys: []string{keymap.SourceMenu}, menu: noPicker, at: -1, cursor: 0, took: true},
		{name: "sort's own key", open: sortPicker, keys: []string{keymap.SortMenu}, menu: noPicker, at: -1, cursor: 0, took: true},
		{name: "other key", open: sourcePicker, keys: []string{keymap.SortMenu}, menu: sourcePicker, at: -1, cursor: 0, took: true},
		{name: "quit", open: sourcePicker, keys: []string{keymap.Close}, menu: sourcePicker, at: -1, cursor: 0, took: false},
		{name: "space", open: sortPicker, keys: []string{keymap.Space}, menu: sortPicker, at: -1, cursor: 0, took: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				b    bar
				at   int
				took bool
			)

			b.show(tt.open, 0)

			for _, key := range tt.keys {
				at, took = b.key(key, 3)
			}

			assert.Equal(t, tt.at, at)
			assert.Equal(t, tt.took, took)
			assert.Equal(t, tt.menu, b.showing())
			assert.Equal(t, tt.cursor, b.cursor)
		})
	}

	var b bar

	b.show(sourcePicker, 4)
	at, took := b.key(keymap.Enter, 3)
	assert.Equal(t, -1, at, "a cursor past the entries chooses none")
	assert.True(t, took)
	assert.Equal(t, noPicker, b.showing())
}

// TestBarOpen covers opening and closing a menu. A cursor before the first entry starts on it, and
// a click's entry takes the cursor.
func TestBarOpen(t *testing.T) {
	t.Parallel()

	var b bar

	assert.Equal(t, noPicker, b.showing())

	b.show(sortPicker, -1)
	assert.Equal(t, sortPicker, b.showing())
	assert.Equal(t, 0, b.cursor)

	b.point(2)
	assert.Equal(t, 2, b.cursor)

	b.show(sourcePicker, 1)
	assert.Equal(t, sourcePicker, b.showing(), "one menu shows at a time")

	b.Close()
	assert.Equal(t, noPicker, b.showing())
}

// TestBarSegments covers the source picker, the separator, and the sort picker in a panel's top
// border. A wide panel labels both, and a panel with the source picker alone shows no separator.
// The open menu's picker takes the accent.
func TestBarSegments(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	wide := layout.FullMinWidth - layout.SidebarWidth

	var b bar

	assert.Equal(t, []string{"Local ▾", " · ", "Year ▾"}, texts(b.Segments("Local", "Year", noToggle, 80, pal)))
	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Year ▾"}, texts(b.Segments("Local", "Year", noToggle, wide, pal)))
	assert.Equal(t, []string{"Local ▾"}, texts(b.Segments("Local", "", noToggle, 80, pal)))
	assert.Equal(t, []string{"source ", "Local ▾"}, texts(b.Segments("Local", "", noToggle, wide, pal)))

	muted, accent := pal.Style(theme.TextMuted, theme.Background, false), pal.Style(theme.Accent, theme.Background, false)
	label := pal.Style(theme.TextDim, theme.Background, false)

	segs := b.Segments("Local", "Year", noToggle, wide, pal)
	assert.Equal(t, []canvas.Style{label, muted, muted, label, muted}, styles(segs))

	b.show(sortPicker, 0)
	assert.Equal(t, accent, b.Segments("Local", "Year", noToggle, wide, pal)[4].Style)

	b.show(sourcePicker, 0)
	assert.Equal(t, accent, b.Segments("Local", "Year", noToggle, wide, pal)[1].Style)
}

// styles returns the styles of a panel's pickers.
//
// Parameters:
//   - menus: the pickers.
//
// Returns:
//   - []canvas.Style: the styles, in order.
func styles(menus []style.Segment) []canvas.Style {
	all := make([]canvas.Style, 0, len(menus))
	for _, seg := range menus {
		all = append(all, seg.Style)
	}

	return all
}

// TestBarDraw covers the open menu over a panel. The source menu is under the source picker with
// its marks and labels, and the sort menu is under the sort picker with its rule.
//
// Each entry takes the clicks on it, and the box those between them, while no menu draws nothing.
func TestBarDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 8}

	var b bar

	menus := b.Segments("Local", "Year", noToggle, 80, pal)
	draw := func(rows []Row, rule int) *canvas.Canvas {
		cv := canvas.New(panel.Width, panel.Height, pal.Base)
		b.draw(cv, &panel, menus, rows, rule, pal)

		return cv
	}

	assert.Empty(t, draw(sortRows([]string{"Year"}, pal), 0).Zones(), "no menu shows")

	b.show(sortPicker, 1)

	sorts := draw(sortRows([]string{"Artist", "Favorites only"}, pal), 1)
	assert.Contains(t, sorts.Plain(), "│ Favorites only │")
	assert.Contains(t, sorts.Plain(), "│────────────────│")

	tags := map[any]bool{}
	for _, zone := range sorts.Zones() {
		tags[zone.Tag] = true
	}

	assert.True(t, tags[itemZone{Menu: sortPicker, Index: 1}])
	assert.True(t, tags[BoxZone{}])

	b.show(sourcePicker, 0)

	marked := pal.Style(theme.Success, theme.Surface, false)
	sources := draw([]Row{{Mark: "●", Name: "Local", Label: "8", MarkStyle: marked, NameStyle: marked, LabelStyle: marked}}, 0)
	row := strings.Split(sources.Plain(), "\n")[2]
	require.Contains(t, row, "● Local")
	assert.Contains(t, row, "8 │")
}

// TestBarToggle covers the favorites toggle after the sort picker. It is an outline star in
// text-muted while off and a filled star in the accent while on, labeled favorites on a wide panel.
// Its span starts after the second separator, and the sort picker's ends before it.
func TestBarToggle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	wide := layout.FullMinWidth - layout.SidebarWidth

	var b bar

	assert.Equal(t, []string{"Local ▾", " · ", "Year ▾", " · ", "☆"}, texts(b.Segments("Local", "Year", toggleOff, 80, pal)))

	on := b.Segments("Local", "Year", toggleOn, wide, pal)
	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Year ▾", " · ", "★ favorites"}, texts(on))
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, false), on[6].Style)
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false),
		b.Segments("Local", "Year", toggleOff, wide, pal)[6].Style)

	area := layout.Rect{Col: 0, Row: 0, Width: 60, Height: 4}
	menus := b.Segments("Local", "Year", toggleOff, 80, pal)
	_, order, favorites := spans(&area, menus)

	assert.Equal(t, canvas.Width("Year ▾"), order.Width)
	assert.Equal(t, canvas.Width("☆"), favorites.Width)
	assert.Equal(t, order.Col+order.Width+canvas.Width(style.Separator), favorites.Col)
	assert.Equal(t, order.Col, sortCol(&area, menus), "the sort menu still lines up under its picker")
}
