// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// fakeCatalog is a lineup of sources with the first active.
type fakeCatalog struct {
	// list holds the sources.
	list []source.Connection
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

// sortedMsg is what a fake sort's command reports.
type sortedMsg struct {
	// at is the entry chosen.
	at int
}

// The fakes serve the pickers.
var (
	_ Catalog = fakeCatalog{list: nil}
	_ Sorts   = fakeSorts{sorted: nil, names: nil, inUse: 0}
)

// Active returns the first source.
func (c fakeCatalog) Active() (source.Connection, bool) {
	if len(c.list) == 0 {
		return source.Connection{}, false
	}

	return c.list[0], true
}

// Choices returns every source.
func (c fakeCatalog) Choices() []sourcelist.Choice {
	choices := make([]sourcelist.Choice, 0, len(c.list))
	for i := range c.list {
		choices = append(choices, sourcelist.Choice{
			Key: c.list[i].Key, Name: c.list[i].Name, Host: "", Count: 0, Status: c.list[i].Status, Counted: false,
		})
	}

	return choices
}

// Bump does nothing, since the pickers start no generation.
func (fakeCatalog) Bump() {}

// Generation returns the first generation.
func (fakeCatalog) Generation() (context.Context, uint64) {
	return context.TODO(), 1
}

// Report drops the outcome.
func (fakeCatalog) Report(uint64, string, error) {}

// Tallied drops the count.
func (fakeCatalog) Tallied(string, int) {}

// InUse returns the entry in use.
func (s fakeSorts) InUse() int {
	return s.inUse
}

// Names returns the entries.
func (s fakeSorts) Names() []string {
	return s.names
}

// Rule shows a rule above the last entry.
func (s fakeSorts) Rule() int {
	return max(len(s.names)-1, 0)
}

// Sort records the entry and reports it.
func (s fakeSorts) Sort(at int) tea.Cmd {
	*s.sorted = append(*s.sorted, at)

	return func() tea.Msg { return sortedMsg{at: at} }
}

// testPickers returns pickers over the local files and a server, with the local files active, and
// a sort menu of two orders whose second is in use. It returns the entries chosen in the sort menu.
func testPickers() (*Pickers, *[]int) {
	var sorted []int

	lineup := fakeCatalog{list: []source.Connection{
		{Key: source.LocalKey, Name: "Local", Status: source.StatusConnected},
		{Key: "server:1", Name: "server", Status: source.StatusOffline},
	}}
	pickers := NewPickers(ActiveSources{Lineup: lineup}, fakeSorts{sorted: &sorted, names: []string{"Name", "Year"}, inUse: 1})

	return &pickers, &sorted
}

// TestActiveSources covers the source side of a tab that lists the active source: its choices are
// the lineup's, the listed source is the active one, and a pick or a step asks the TUI for another
// active source.
func TestActiveSources(t *testing.T) {
	t.Parallel()

	side := ActiveSources{Lineup: fakeCatalog{list: []source.Connection{{Key: source.LocalKey, Name: "Local"}}}}

	assert.Equal(t, source.LocalKey, side.Listed())
	assert.Len(t, side.Choices(), 1)
	assert.Equal(t, ActivateSourceMsg{Key: "server:1", Step: 0}, side.Choose("server:1")())
	assert.Equal(t, ActivateSourceMsg{Key: "", Step: -1}, side.Step(-1)())
	assert.Empty(t, ActiveSources{Lineup: fakeCatalog{list: nil}}.Listed(), "no source")
}

// TestPickersKeys covers the pickers' keys. [ and ] step through the sources. ctrl+s and ctrl+o
// open their menus on the entry in use, and switch between them while one shows. A menu takes
// every key but the quit keys, and enter chooses the entry under its cursor. Other keys are the
// tab's while no menu shows.
func TestPickersKeys(t *testing.T) {
	t.Parallel()

	pickers, sorted := testPickers()

	cmd, took := pickers.Key(keymap.NextSource)
	require.True(t, took)
	assert.Equal(t, ActivateSourceMsg{Key: "", Step: 1}, cmd())

	cmd, took = pickers.Key(keymap.PrevSource)
	require.True(t, took)
	assert.Equal(t, ActivateSourceMsg{Key: "", Step: -1}, cmd())

	_, took = pickers.Key(keymap.Enter)
	assert.False(t, took, "enter is the tab's while no menu shows")

	_, took = pickers.Key(keymap.SortMenu)
	require.True(t, took)
	require.True(t, pickers.Menu())
	assert.Equal(t, 1, pickers.bar.Cursor(), "the order in use")

	_, _ = pickers.Key(keymap.SourceMenu)
	assert.Equal(t, menu.Sources, pickers.bar.Showing())
	assert.Equal(t, 0, pickers.bar.Cursor(), "the source listed")

	_, took = pickers.Key(keymap.Close)
	assert.False(t, took, "the quit keys are the TUI's")

	_, took = pickers.Key(keymap.Space)
	assert.True(t, took)

	_, _ = pickers.Key(keymap.Down)

	cmd, took = pickers.Key(keymap.Enter)
	require.True(t, took)
	assert.Equal(t, ActivateSourceMsg{Key: "server:1", Step: 0}, cmd())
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

// TestPickersAlone covers a tab with the source picker alone: ctrl+o and the sort picker are the
// tab's, the source menu's ctrl+o does nothing, and a choice past the sources asks nothing.
func TestPickersAlone(t *testing.T) {
	t.Parallel()

	pickers := NewPickers(ActiveSources{Lineup: fakeCatalog{list: []source.Connection{{Key: source.LocalKey}}}}, nil)

	_, took := pickers.Key(keymap.SortMenu)
	assert.False(t, took)

	_, took = pickers.Click(menu.PickerZone{Menu: menu.Sorts})
	assert.False(t, took)

	_, _ = pickers.Key(keymap.SourceMenu)
	_, _ = pickers.Key(keymap.SortMenu)
	assert.Equal(t, menu.Sources, pickers.bar.Showing())
	assert.Nil(t, pickers.choose(menu.Sources, 3))
	assert.Len(t, pickers.rows(designtest.Palette(t)), 1)
}

// TestPickersSortsEmpty covers a sort menu with nothing to offer: it stays closed, and its picker
// takes no click mark.
func TestPickersSortsEmpty(t *testing.T) {
	t.Parallel()

	var sorted []int

	pickers := NewPickers(ActiveSources{Lineup: fakeCatalog{list: nil}}, fakeSorts{sorted: &sorted, names: nil, inUse: 0})

	_, took := pickers.Key(keymap.SortMenu)
	assert.True(t, took)
	assert.False(t, pickers.Menu())

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 60, Height: 8}
	menus := pickers.Segments("Local", "Name", area.Width, pal)
	cv := canvas.New(area.Width, area.Height, pal.Base)

	pickers.Draw(cv, &area, menus, pal)

	for _, zone := range cv.Zones() {
		assert.NotEqual(t, menu.PickerZone{Menu: menu.Sorts}, zone.Tag)
	}
}

// TestPickersMouse covers the pointer. A click on a picker opens its menu. While a menu shows, the
// wheel over it moves its cursor and does nothing elsewhere, a click on an entry chooses it, one
// on the box does nothing, and one elsewhere closes the menu. No menu leaves the wheel to the tab.
func TestPickersMouse(t *testing.T) {
	t.Parallel()

	pickers, sorted := testPickers()

	_, took := pickers.Scroll(menu.BoxZone{}, keymap.Down)
	assert.False(t, took)

	_, took = pickers.Click("row")
	assert.False(t, took, "a zone of the tab's")

	_, took = pickers.Click(menu.PickerZone{Menu: menu.Sorts})
	require.True(t, took)
	assert.Equal(t, menu.Sorts, pickers.bar.Showing())

	_, took = pickers.Scroll(menu.ItemZone{Menu: menu.Sorts, Index: 0}, keymap.Up)
	assert.True(t, took)
	assert.Equal(t, 0, pickers.bar.Cursor())

	_, took = pickers.Scroll("row", keymap.Down)
	assert.True(t, took)
	assert.Equal(t, 0, pickers.bar.Cursor())

	cmd, took := pickers.Click(menu.BoxZone{})
	assert.True(t, took)
	assert.Nil(t, cmd)

	cmd, _ = pickers.Click(menu.ItemZone{Menu: menu.Sorts, Index: 1})
	assert.Equal(t, sortedMsg{at: 1}, cmd())
	assert.Equal(t, []int{1}, *sorted)

	_, _ = pickers.Click(menu.PickerZone{Menu: menu.Sources})
	assert.Nil(t, pickers.menuClick(menu.ItemZone{Menu: menu.Sources, Index: 5}), "no entry there")

	_, _ = pickers.Click(menu.PickerZone{Menu: menu.Sources})
	_, took = pickers.Click("row")
	assert.True(t, took)
	assert.False(t, pickers.Menu())

	_, _ = pickers.Click(menu.PickerZone{Menu: menu.Sources})
	pickers.Close()
	assert.False(t, pickers.Menu())
}

// TestPickersDraw covers the open menu over a panel: the source menu lists each source with its
// status, and the sort menu its orders below a rule. Both pickers take clicks.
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
	assert.True(t, tags[menu.PickerZone{Menu: menu.Sources}])
	assert.True(t, tags[menu.PickerZone{Menu: menu.Sorts}])

	_, _ = pickers.Key(keymap.SourceMenu)

	plain, _ := draw()
	assert.Contains(t, plain, "× server")

	_, _ = pickers.Key(keymap.SortMenu)

	plain, _ = draw()
	assert.Contains(t, plain, "│ Year │")
	assert.Equal(t, 1, strings.Count(plain, "│──────│"))
}
