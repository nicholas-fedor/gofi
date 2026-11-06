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

// drawn returns the text of the Tracks panel drawn at 120x36, and its zones' tags.
func drawn(t *testing.T, state *State) (string, map[any]bool) {
	t.Helper()

	area := layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: boardHeight}
	cv := tracksCanvas(t, area, &playback.State{}, state)

	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		tags[zone.Tag] = true
	}

	return cv.Plain(), tags
}

// TestTrackPickers covers the Tracks view's pickers. ctrl+s opens the source menu, which takes
// every key but the quit keys while it shows and asks the TUI for the source chosen. The panel
// shows it under the source picker. The listing keeps its cursor meanwhile.
func TestTrackPickers(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	cmd, took := press(state, keymap.SourceMenu)
	require.True(t, took)
	require.Nil(t, cmd)
	require.True(t, state.Menu())

	plain, tags := drawn(t, state)
	assert.Contains(t, plain, "● "+serverName)
	assert.Contains(t, strings.Split(plain, "\n")[0], "source "+localName+" ▾")
	assert.True(t, tags[menu.ItemZone{Menu: menu.Sources, Index: 1}])

	_, took = press(state, keymap.Add)
	assert.True(t, took, "the menu takes the view's keys")

	_, took = press(state, keymap.Close)
	assert.False(t, took, "the quit keys are the TUI's")

	_, _ = press(state, keymap.Down)

	cmd, _ = press(state, keymap.Enter)
	require.NotNil(t, cmd)
	assert.Equal(t, view.ActivateSourceMsg{Key: designtest.ServerKey, Step: 0}, cmd())
	assert.False(t, state.Menu())
	assert.Equal(t, 0, state.Cursor())
}

// TestTrackSorts covers the Tracks view's sort menu, which offers the one order and Favorites only
// while gofi keeps favorites. Its picker takes clicks then, and Favorites only lists the favorite
// tracks alone. Without favorites the menu stays closed and its picker takes no click.
func TestTrackSorts(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	_, took := press(state, keymap.SortMenu)
	assert.True(t, took)
	assert.False(t, state.Menu(), "gofi keeps no favorites")

	_, tags := drawn(t, state)
	assert.False(t, tags[menu.PickerZone{Menu: menu.Sorts}])

	liked := listingTracks(t, source.LocalKey, 1, 1)
	state.rt.Favorites = liked

	_, tags = drawn(t, state)
	assert.True(t, tags[menu.PickerZone{Menu: menu.Sorts}])

	_, took = state.Click(menu.PickerZone{Menu: menu.Sorts})
	require.True(t, took)
	require.True(t, state.Menu())

	plain, _ := drawn(t, state)
	assert.Contains(t, plain, "│ "+caption.FavoritesOnly+" │")
	assert.Contains(t, plain, "│────")

	_, _ = press(state, keymap.Down)

	cmd, _ := press(state, keymap.Enter)
	landTrackPages(t, state, cmd)
	assert.True(t, state.FavoritesOnly())
	assert.Equal(t, []int{0}, liked.Offsets())
	assert.Equal(t, caption.FavoritesOnly, state.order())

	_, _ = press(state, keymap.SortMenu)
	_, _ = press(state, keymap.Up)

	cmd, _ = press(state, keymap.Enter)
	landTrackPages(t, state, cmd)
	assert.False(t, state.FavoritesOnly())
}

// TestTrackMenuCloses covers what closes an open menu beside its keys: a click elsewhere, which
// does nothing else, opening the view again, and a panel with no room, as in a layout without the
// main panel. The wheel elsewhere does nothing while it shows.
func TestTrackMenuCloses(t *testing.T) {
	t.Parallel()

	state := twoSources(t)

	_, _ = state.Click(menu.PickerZone{Menu: menu.Sources})
	require.True(t, state.Menu())

	_, took := state.Scroll(RowZone{Index: 1}, keymap.Down)
	assert.True(t, took)
	assert.Equal(t, 0, state.Cursor(), "the wheel outside the menu does nothing")

	_, took = state.Click(RowZone{Index: 2})
	assert.True(t, took)
	assert.False(t, state.Menu())
	assert.Equal(t, 0, state.Cursor(), "the click only closes the menu")

	_, _ = press(state, keymap.SourceMenu)
	assert.Nil(t, state.Open())
	assert.False(t, state.Menu())

	_, _ = press(state, keymap.SourceMenu)
	assert.Nil(t, state.Resize(layout.Rect{}))
	assert.False(t, state.Menu())
}

// TestTrackSortsSide covers the sort side of the pickers on its own: the entry in use, the rule
// above Favorites only, and the entries chosen while gofi keeps no favorites, which list nothing
// new.
func TestTrackSortsSide(t *testing.T) {
	t.Parallel()

	state := twoSources(t)
	side := sorts{state: state}

	assert.Nil(t, side.Names())
	assert.Equal(t, 1, side.Rule())
	assert.Equal(t, 0, side.InUse())
	assert.Nil(t, side.Sort(1), "gofi keeps no favorites")
	assert.Nil(t, side.Sort(0), "the view lists every track already")

	state.favorites = true
	assert.Equal(t, 1, side.InUse())
}
