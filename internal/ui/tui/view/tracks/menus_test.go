// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// twoSources returns an open Tracks view over the local files and the Navidrome server, with the
// local files active and their tracks landed.
func twoSources(t *testing.T) *State {
	t.Helper()

	files := listingTracks(t, source.LocalKey, 3, 3)
	server := listingTracks(t, designtest.ServerKey, 2, 2)
	state, _, _ := newTestTracks(t, boardRows,
		trackSource(source.LocalKey, localName, files), trackSource(designtest.ServerKey, serverName, server))

	landTrackPages(t, state, openActive(state))

	return state
}

// TestSourceMenu covers the source menu. ctrl+s opens it on the active source, and while it shows
// it takes every key but the quit keys. Enter on another source asks the TUI to make it active,
// and esc closes the menu choosing nothing.
func TestSourceMenu(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	cmd, took := press(state, keymap.SourceMenu)
	require.True(t, took)
	require.Nil(t, cmd)
	require.True(t, state.Menu())
	assert.Equal(t, menu.Sources, state.bar.Showing())
	assert.Equal(t, 0, state.bar.Cursor(), "the cursor starts on the active source")

	for _, key := range []string{keymap.Space, keymap.Add, keymap.PrevSource} {
		cmd, took = press(state, key)
		assert.True(t, took, "the menu takes %s", key)
		assert.Nil(t, cmd)
	}

	_, took = press(state, keymap.Close)
	assert.False(t, took, "the quit keys are the TUI's")

	_, _ = press(state, keymap.Down)

	cmd, took = press(state, keymap.Enter)
	require.True(t, took)
	require.NotNil(t, cmd)
	assert.Equal(t, view.ActivateSourceMsg{Key: designtest.ServerKey, Step: 0}, cmd())
	assert.False(t, state.Menu())

	_, _ = press(state, keymap.SourceMenu)
	cmd, _ = press(state, keymap.Esc)
	assert.Nil(t, cmd)
	assert.False(t, state.Menu())
}

// TestSortMenu covers the sort menu. ctrl+o opens it while gofi keeps favorites, with the cursor
// on the order in use, and the two menus' keys switch between them. Without favorites the sort
// menu stays closed, from the source menu too.
func TestSortMenu(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	_, _ = press(state, keymap.SortMenu)
	assert.False(t, state.Menu(), "gofi keeps no favorites")

	_, _ = press(state, keymap.SourceMenu)
	_, _ = press(state, keymap.SortMenu)
	assert.Equal(t, menu.Sources, state.bar.Showing(), "the source menu stays open")

	state.rt.Favorites = listingTracks(t, source.LocalKey, 1, 1)

	_, _ = press(state, keymap.SortMenu)
	assert.Equal(t, menu.Sorts, state.bar.Showing())
	assert.Equal(t, []string{sortLabel, caption.FavoritesOnly}, state.sortNames())

	_, _ = press(state, keymap.SourceMenu)
	assert.Equal(t, menu.Sources, state.bar.Showing())

	state.favorites = true
	state.openSorts()
	assert.Equal(t, 1, state.bar.Cursor(), "Favorites only is in use")
	assert.Equal(t, caption.FavoritesOnly, state.order())
}

// TestMenuChoices covers the source menu's choices: a choice past the sources asks nothing, and
// each source shows with its status in the menu's rows.
func TestMenuChoices(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	assert.Nil(t, state.choose(menu.Sources, 2))
	assert.Nil(t, state.menuRows(designtest.Palette(t)), "no menu shows")

	state.openSources()

	rows := state.menuRows(designtest.Palette(t))
	require.Len(t, rows, 2)
	assert.Equal(t, localName, rows[0].Name)
	assert.Equal(t, "●", rows[0].Mark)
	assert.Equal(t, serverName, rows[1].Name)
}

// TestMenuMouse covers the pointer while a menu shows. A click on an entry chooses it, a click on
// the menu's box does nothing, and a click anywhere else closes the menu. The wheel over the menu
// moves its cursor and does nothing elsewhere. A click on the source picker opens the source menu,
// and one on the sort picker opens nothing without favorites.
func TestMenuMouse(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	cmd, took := state.Click(menu.PickerZone{Menu: menu.Sorts})
	assert.True(t, took)
	assert.Nil(t, cmd)
	assert.False(t, state.Menu(), "without favorites the sort menu has nothing to offer")

	_, took = state.Click(menu.PickerZone{Menu: menu.Sources})
	require.True(t, took)
	require.True(t, state.Menu())

	cmd, took = state.Scroll(menu.BoxZone{}, keymap.Down)
	assert.True(t, took)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, state.bar.Cursor())

	_, took = state.Scroll(RowZone{Index: 0}, keymap.Up)
	assert.True(t, took)
	assert.Equal(t, 1, state.bar.Cursor(), "the wheel outside the menu does nothing")

	cmd, took = state.Click(menu.BoxZone{})
	assert.True(t, took)
	assert.Nil(t, cmd)
	assert.True(t, state.Menu())

	cmd, took = state.Click(menu.ItemZone{Menu: menu.Sources, Index: 0})
	require.True(t, took)
	require.NotNil(t, cmd)
	assert.Equal(t, view.ActivateSourceMsg{Key: source.LocalKey, Step: 0}, cmd())
	assert.False(t, state.Menu())

	assert.Nil(t, state.menuClick(menu.ItemZone{Menu: menu.Sources, Index: 5}), "no entry there")

	state.openSources()

	_, took = state.Click(RowZone{Index: 2})
	assert.True(t, took)
	assert.False(t, state.Menu(), "a click elsewhere closes the menu")
	assert.Equal(t, 0, state.list.Cursor(), "and does nothing else")
}

// TestMenuCloses covers what closes an open menu beside its keys: opening the view again, and a
// panel with no room, as in a layout without the main panel.
func TestMenuCloses(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	state.openSources()
	assert.Nil(t, state.Open())
	assert.False(t, state.Menu())

	state.openSources()
	assert.Nil(t, state.Resize(layout.Rect{}))
	assert.False(t, state.Menu())
}

// TestDrawMenus covers the panel with an open menu: the source menu under the source picker with
// each source and its mark, and the sort menu with Favorites only below a rule. The source picker
// takes clicks.
func TestDrawMenus(t *testing.T) {
	t.Parallel()

	state := twoSources(t)
	area := layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: boardHeight}

	state.openSources()

	cv := tracksCanvas(t, area, &playback.State{}, state)
	plain := cv.Plain()

	assert.Contains(t, plain, "● "+serverName)
	assert.Contains(t, strings.Split(plain, "\n")[0], "source "+localName+" ▾")

	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		tags[zone.Tag] = true
	}

	assert.True(t, tags[menu.PickerZone{Menu: menu.Sources}])
	assert.True(t, tags[menu.ItemZone{Menu: menu.Sources, Index: 1}])

	state.rt.Favorites = listingTracks(t, source.LocalKey, 1, 1)
	state.openSorts()

	sorts := tracksCanvas(t, area, &playback.State{}, state).Plain()
	assert.Contains(t, sorts, "│ "+caption.FavoritesOnly+" │")
	assert.Contains(t, sorts, "│────")
}

// TestSortPickerClick covers a click on the sort picker. While gofi keeps favorites, the sort
// picker takes clicks and opens the sort menu, as ctrl+o does. Without favorites it offers
// nothing to choose and takes no click.
func TestSortPickerClick(t *testing.T) {
	t.Parallel()

	state := twoSources(t)
	area := layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: boardHeight}

	// marked reports whether the drawn panel marks the sort picker.
	marked := func() bool {
		for _, zone := range tracksCanvas(t, area, &playback.State{}, state).Zones() {
			if zone.Tag == (menu.PickerZone{Menu: menu.Sorts}) {
				return true
			}
		}

		return false
	}

	assert.False(t, marked(), "no favorites, nothing to choose")

	state.rt.Favorites = listingTracks(t, source.LocalKey, 1, 1)
	assert.True(t, marked())

	cmd, took := state.Click(menu.PickerZone{Menu: menu.Sorts})
	assert.True(t, took)
	assert.Nil(t, cmd)
	assert.Equal(t, menu.Sorts, state.bar.Showing())
}
