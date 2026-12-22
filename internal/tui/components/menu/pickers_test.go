// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// fakeSources is a source side whose menu offers entries, with the first listed.
type fakeSources struct {
	// entries are the menu's entries.
	entries []SourceEntry
}

// fakeSorts is a sort side whose menu offers names, recording the entry each choice lists in.
type fakeSorts struct {
	// sorted records the entries chosen, in order.
	sorted *[]int
	// names are the menu's entries, or nil while it offers nothing.
	names []string
	// inUse is the entry in use.
	inUse int
}

// fakeFavorites is a Favorites only filter that counts its toggles.
type fakeFavorites struct {
	// offered reports whether the tab offers the filter.
	offered bool
	// on reports whether the filter applies.
	on bool
	// toggles counts the toggles.
	toggles int
}

// Offered reports whether the tab offers the filter.
//
// Returns:
//   - bool: offered.
func (f *fakeFavorites) Offered() bool {
	return f.offered
}

// On reports whether the filter applies.
//
// Returns:
//   - bool: on.
func (f *fakeFavorites) On() bool {
	return f.on
}

// Toggle turns the filter on or off and counts it.
//
// Returns:
//   - tea.Cmd: nil.
func (f *fakeFavorites) Toggle() tea.Cmd {
	f.on = !f.on
	f.toggles++

	return nil
}

// chosenMsg is what a fake source side's pick reports.
type chosenMsg struct {
	// key is the source chosen.
	key string
}

// steppedMsg is what a fake source side's step reports.
type steppedMsg struct {
	// by is the places stepped.
	by int
}

// sortedMsg is what a fake sort's command reports.
type sortedMsg struct {
	// at is the entry chosen.
	at int
}

// The fakes serve the pickers.
var (
	_ Sources = fakeSources{entries: nil}
	_ Sorts   = fakeSorts{sorted: nil, names: nil, inUse: 0}
)

// Choices returns the entries.
//
// Returns:
//   - []SourceEntry: the entries.
func (f fakeSources) Choices() []SourceEntry {
	return f.entries
}

// Choose reports the source chosen.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: reports the source.
func (fakeSources) Choose(key string) tea.Cmd {
	return func() tea.Msg { return chosenMsg{key: key} }
}

// Listed returns the key of the first entry, or "" for none.
//
// Returns:
//   - string: the key, or empty.
func (f fakeSources) Listed() string {
	if len(f.entries) == 0 {
		return ""
	}

	return f.entries[0].Key
}

// Step reports the places stepped.
//
// Parameters:
//   - by: how many places to step.
//
// Returns:
//   - tea.Cmd: reports the step.
func (fakeSources) Step(by int) tea.Cmd {
	return func() tea.Msg { return steppedMsg{by: by} }
}

// InUse returns the entry in use.
//
// Returns:
//   - int: the entry's index.
func (s fakeSorts) InUse() int {
	return s.inUse
}

// Names returns the entries.
//
// Returns:
//   - []string: the names.
func (s fakeSorts) Names() []string {
	return s.names
}

// Rule shows a rule above the last entry.
//
// Returns:
//   - int: the index of the last entry.
func (s fakeSorts) Rule() int {
	return max(len(s.names)-1, 0)
}

// Sort records the entry and reports it.
//
// Parameters:
//   - at: the entry's index.
//
// Returns:
//   - tea.Cmd: reports the entry.
func (s fakeSorts) Sort(at int) tea.Cmd {
	*s.sorted = append(*s.sorted, at)

	return func() tea.Msg { return sortedMsg{at: at} }
}

// testPickers returns pickers over the local files and an offline server, with the local files
// listed.
//
// Their sort menu has two orders, and the second is in use. It also returns the entries chosen in
// the sort menu.
//
// Returns:
//   - *Pickers: the pickers.
//   - *[]int: the indexes of the entries chosen, in order.
func testPickers() (*Pickers, *[]int) {
	var sorted []int

	sources := fakeSources{entries: []SourceEntry{
		{Key: "local", Name: "Local", Mark: "●", MarkTone: theme.Success, Label: "", LabelTone: theme.TextDim},
		{Key: "server:1", Name: "server", Mark: "×", MarkTone: theme.Error, Label: "offline", LabelTone: theme.Error},
	}}
	pickers := NewPickers(sources, fakeSorts{sorted: &sorted, names: []string{"Name", "Year"}, inUse: 1})

	return &pickers, &sorted
}

// TestPickersKeys covers the pickers' keys.
//
// [ and ] step through the sources. ctrl+s and ctrl+o open their menus on the entry in use, and
// switch between them while one shows. A menu takes every key but the quit keys, and enter chooses
// the entry under its cursor. Other keys are the tab's while no menu shows.
func TestPickersKeys(t *testing.T) {
	t.Parallel()

	pickers, sorted := testPickers()

	cmd, took := pickers.Key(keymap.NextSource)
	require.True(t, took)
	assert.Equal(t, steppedMsg{by: 1}, cmd())

	cmd, took = pickers.Key(keymap.PrevSource)
	require.True(t, took)
	assert.Equal(t, steppedMsg{by: -1}, cmd())

	_, took = pickers.Key(keymap.Enter)
	assert.False(t, took, "enter is the tab's while no menu shows")

	_, took = pickers.Key(keymap.SortMenu)
	require.True(t, took)
	require.True(t, pickers.Menu())
	assert.Equal(t, 1, pickers.bar.cursor, "the order in use")

	_, _ = pickers.Key(keymap.SourceMenu)
	assert.Equal(t, sourcePicker, pickers.bar.showing())
	assert.Equal(t, 0, pickers.bar.cursor, "the source listed")

	_, took = pickers.Key(keymap.Close)
	assert.False(t, took, "the quit keys are the TUI's")

	_, took = pickers.Key(keymap.Space)
	assert.True(t, took)

	_, _ = pickers.Key(keymap.Down)

	cmd, took = pickers.Key(keymap.Enter)
	require.True(t, took)
	assert.Equal(t, chosenMsg{key: "server:1"}, cmd())
	assert.False(t, pickers.Menu())

	_, _ = pickers.Key(keymap.SourceMenu)
	_, _ = pickers.Key(keymap.SortMenu)
	_, _ = pickers.Key(keymap.Up)

	cmd, _ = pickers.Key(keymap.Enter)
	assert.Equal(t, sortedMsg{at: 0}, cmd())
	assert.Equal(t, []int{0}, *sorted)

	_, _ = pickers.Key(keymap.SourceMenu)
	_, _ = pickers.Key(keymap.Esc)
	assert.False(t, pickers.Menu())
}

// TestPickersAlone covers a tab with the source picker alone. ctrl+o and the sort picker are the
// tab's, and the source menu's ctrl+o does nothing. A choice past the sources returns nothing.
func TestPickersAlone(t *testing.T) {
	t.Parallel()

	pickers := NewPickers(fakeSources{entries: []SourceEntry{{Key: "local"}}}, nil)

	_, took := pickers.Key(keymap.SortMenu)
	assert.False(t, took)

	_, took = pickers.Click(pickerZone{Menu: sortPicker})
	assert.False(t, took)

	_, _ = pickers.Key(keymap.SourceMenu)
	_, _ = pickers.Key(keymap.SortMenu)
	assert.Equal(t, sourcePicker, pickers.bar.showing())
	assert.Nil(t, pickers.choose(sourcePicker, 3))
	assert.Len(t, pickers.rows(designtest.Palette(t)), 1)
}

// TestPickersOpenSort covers opening the sort menu without its key, as a tab does once its entries
// change. It opens on the entry in use, and a tab with no sort side opens nothing.
func TestPickersOpenSort(t *testing.T) {
	t.Parallel()

	var sorted []int

	pickers := NewPickers(fakeSources{entries: nil}, fakeSorts{sorted: &sorted, names: []string{"a", "b"}, inUse: 1})
	pickers.OpenSort()
	assert.Equal(t, sortPicker, pickers.bar.showing())

	alone := NewPickers(fakeSources{entries: nil}, nil)
	alone.OpenSort()
	assert.False(t, alone.Menu())
}

// TestPickersSortsEmpty covers a sort menu with nothing to offer, which does not open and whose
// picker takes no click mark.
func TestPickersSortsEmpty(t *testing.T) {
	t.Parallel()

	var sorted []int

	pickers := NewPickers(fakeSources{entries: nil}, fakeSorts{sorted: &sorted, names: nil, inUse: 0})

	_, took := pickers.Key(keymap.SortMenu)
	assert.True(t, took)
	assert.False(t, pickers.Menu())

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 60, Height: 8}
	menus := pickers.Segments("Local", "Name", area.Width, pal)
	cv := canvas.New(area.Width, area.Height, pal.Base)

	pickers.Draw(cv, &area, menus, pal)

	for _, zone := range cv.Zones() {
		assert.NotEqual(t, pickerZone{Menu: sortPicker}, zone.Tag)
	}
}

// TestPickersDraw covers the open menu over a panel. The source menu lists each source with its
// status mark and label in their colors, and the sort menu its orders below a rule, and both
// pickers take clicks.
func TestPickersDraw(t *testing.T) {
	t.Parallel()

	pickers, _ := testPickers()
	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 60, Height: 8}

	// draw draws the pickers and their open menu, returning the text and the zones' tags.
	draw := func() (string, map[any]bool) {
		menus := pickers.Segments("Local", "Year", area.Width, pal)
		cv := canvas.New(area.Width, area.Height, pal.Base)

		pickers.Draw(cv, &area, menus, pal)

		tags := map[any]bool{}
		for _, zone := range cv.Zones() {
			tags[zone.Tag] = true
		}

		return cv.Plain(), tags
	}

	_, tags := draw()
	assert.True(t, tags[pickerZone{Menu: sourcePicker}])
	assert.True(t, tags[pickerZone{Menu: sortPicker}])

	_, _ = pickers.Key(keymap.SourceMenu)

	plain, _ := draw()
	assert.Contains(t, plain, "× server")
	assert.Equal(t, Row{
		Mark: "×", Name: "server", Label: "offline", MarkStyle: pal.Style(theme.Error, theme.Surface, false),
		NameStyle: pal.Style(theme.Text, theme.Surface, false), LabelStyle: pal.Style(theme.Error, theme.Surface, false),
	}, pickers.rows(pal)[1])

	_, _ = pickers.Key(keymap.SortMenu)

	plain, _ = draw()
	assert.Contains(t, plain, "│ Year │")
	assert.Equal(t, 1, strings.Count(plain, "│──────│"))
}

// TestPickersFavorites covers the toggle through the pickers, which shows while the tab offers the
// filter and which F or a click turns on or off. A tab that does not offer it shows no toggle and
// leaves F and the click to others.
func TestPickersFavorites(t *testing.T) {
	t.Parallel()

	var sorted []int

	favorites := &fakeFavorites{offered: true, on: false, toggles: 0}
	pickers := NewPickers(fakeSources{entries: nil}, fakeSorts{sorted: &sorted, names: []string{"Year"}, inUse: 0})
	pickers.UseFavorites(favorites)

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 60, Height: 8}
	menus := pickers.Segments("Local", "Year", area.Width, pal)
	assert.Equal(t, "☆", menus[len(menus)-1].Text)

	_, took := pickers.Key(keymap.FavoritesOnly)
	assert.True(t, took)
	assert.True(t, favorites.on)

	cv := canvas.New(area.Width, area.Height, pal.Base)
	style.DrawPanel(cv, &area, &style.Panel{
		Title: "Albums", Count: "", Picked: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: menus,
		CountCells: 0, Dashes: 0, Focused: true,
	}, pal)
	pickers.Draw(cv, &area, menus, pal)

	top, _, _ := strings.Cut(cv.Plain(), "\n")
	zone, _ := cv.Zones().At(canvas.Width(top[:strings.Index(top, "☆")]), 0)
	assert.Equal(t, favoritesZone{}, zone.Tag)

	_, took = pickers.Click(zone.Tag)
	assert.True(t, took)
	assert.Equal(t, 2, favorites.toggles)

	favorites.offered = false

	assert.Len(t, pickers.Segments("Local", "Year", area.Width, pal), 3, "no toggle while not offered")

	_, took = pickers.Key(keymap.FavoritesOnly)
	assert.False(t, took)
}
