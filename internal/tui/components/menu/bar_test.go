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
//   - esc closes the menu, as the open menu's own key does. The other menu's key does nothing.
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

// TestBarSegments covers the pickers in a panel's top border. The source picker comes first, then
// the separator and the sort picker. A wide panel labels both, and a panel with the source picker
// alone shows no separator. The open menu's picker takes the accent.
func TestBarSegments(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	wide := layout.FullMinWidth - layout.SidebarWidth

	var b bar

	assert.Equal(t, []string{"Local ▾", " · ", "Year ▾"}, texts(b.Segments("Local", "Year", 80, pal)))
	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Year ▾"}, texts(b.Segments("Local", "Year", wide, pal)))
	assert.Equal(t, []string{"Local ▾"}, texts(b.Segments("Local", "", 80, pal)))
	assert.Equal(t, []string{"source ", "Local ▾"}, texts(b.Segments("Local", "", wide, pal)))

	muted, accent := pal.Style(theme.TextMuted, theme.Background, false), pal.Style(theme.Accent, theme.Background, false)
	label := pal.Style(theme.TextDim, theme.Background, false)

	segs := b.Segments("Local", "Year", wide, pal)
	assert.Equal(t, []canvas.Style{label, muted, muted, label, muted}, styles(segs))

	b.show(sortPicker, 0)
	assert.Equal(t, accent, b.Segments("Local", "Year", wide, pal)[4].Style)

	b.show(sourcePicker, 0)
	assert.Equal(t, accent, b.Segments("Local", "Year", wide, pal)[1].Style)
}

// styles returns the styles of a panel's pickers.
func styles(menus []style.Segment) []canvas.Style {
	all := make([]canvas.Style, 0, len(menus))
	for _, seg := range menus {
		all = append(all, seg.Style)
	}

	return all
}

// TestBarZones covers where the pickers sit in a panel's top border and the zones that mark
// them. The source picker runs to the separator and the sort picker from after it. Menus without a
// separator are the source picker whole. The source menu's names start 6 cells before the
// source picker's arrow, and the sort menu's under the sort picker's text.
func TestBarZones(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 60, Height: 4}

	var b bar

	menus := b.Segments("Local", "Year", 80, pal)
	spec := style.Panel{
		Title: "Tracks", Count: "", Picked: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: menus,
		CountCells: 0, Dashes: 0, Focused: true,
	}
	cv := canvas.New(area.Width, area.Height, pal.Base)
	style.DrawPanel(cv, &area, &spec, pal)
	markPickers(cv, &area, menus)

	top, _, _ := strings.Cut(cv.Plain(), "\n")
	at := func(text string) any {
		zone, _ := cv.Zones().At(canvas.Width(top[:strings.Index(top, text)]), 0)

		return zone.Tag
	}

	assert.Equal(t, pickerZone{Menu: sourcePicker}, at("Local"))
	assert.Equal(t, pickerZone{Menu: sortPicker}, at("Year"))
	assert.Nil(t, at("·"))

	source, order := spans(&area, menus)
	assert.Equal(t, style.MenusCol(&area, menus), source.Col)
	assert.Equal(t, sortCol(&area, menus), order.Col)
	assert.Equal(t, source.Col+canvas.Width("Local ▾")-1-6, sourceCol(&area, menus))
	assert.Equal(t, style.MenusCol(&area, nil), sourceCol(&area, nil), "no picker, no arrow")

	alone := canvas.New(area.Width, area.Height, pal.Base)
	markSourcePicker(alone, &area, menus)
	zone, _ := alone.Zones().At(order.Col, 0)
	assert.Nil(t, zone.Tag, "the sort picker takes no click")

	whole, none := spans(&area, b.Segments("Local", "", 80, pal))
	assert.Equal(t, canvas.Width("Local ▾"), whole.Width)
	assert.Equal(t, layout.Rect{}, none)
}

// TestBarDraw covers the open menu over a panel: the source menu with its marks and labels under
// the source picker, and the sort menu with its rule under the sort picker. Each entry takes the
// clicks on it, and the box those between them. No menu draws nothing.
func TestBarDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 8}

	var b bar

	menus := b.Segments("Local", "Year", 80, pal)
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
