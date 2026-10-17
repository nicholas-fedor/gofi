// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// TestSortMenuZones covers the sort menu's entries: the wheel moves its cursor, and a click on an
// order lists the albums in it and closes the menu.
func TestSortMenuZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "Recently added", 0)
	require.True(t, r.m.view.sort.open)

	col, row := r.cellOf(t, "│ Year", 2)
	r.wheel(t, col+2, row, tea.MouseWheelDown)
	assert.Equal(t, 1, r.m.view.sort.cursor)

	r.click(t, col+2, row)
	assert.False(t, r.m.view.sort.open)
	assert.Equal(t, sources.SortYear, r.local.queries[len(r.local.queries)-1].Sort)
}

// TestToastZones covers the toasts: a click dismisses the toast under it and leaves the others,
// and a place the stack does not hold changes nothing.
func TestToastZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.m.view.toasts.Push(toast.Error, "First", "the first body")
	r.m.view.toasts.Push(toast.Error, "Second", "the second body")
	r.m.keepZones()

	r.clickText(t, "the first body", 0)
	assert.Equal(t, []string{"Second"}, titlesOf(&r.m.view.toasts))

	r.m.view.toasts.Dismiss(3)
	r.m.view.toasts.Dismiss(-1)
	assert.Equal(t, []string{"Second"}, titlesOf(&r.m.view.toasts))

	r.clickText(t, "the second body", 0)
	assert.Empty(t, r.m.view.toasts.Shown())
}

// searchRig builds the model of searchModel with the mouse on and the search for "boards"
// landed, where Navidrome finds an artist, an album and two tracks.
func searchRig(t *testing.T) (*mouseRig, searchFakes) {
	t.Helper()

	m, ctrl, fakes := searchModel(t)
	fakes.searchers[navidromeKey].reply = answerWith(0, navidromeResults(), nil)

	clock := &testClock{now: time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)}
	m.opts.Mouse = true
	m.pointer.clock = clock.read

	searched(t, m, "boards")

	return &mouseRig{m: m, ctrl: ctrl, local: nil, server: nil, tested: nil, admin: nil, clock: clock}, fakes
}

// TestSearchZones covers the Search view's results: a click moves the focus to the results and
// selects a row, the wheel moves across them, and a double-click on a track plays it.
func TestSearchZones(t *testing.T) {
	t.Parallel()

	r, _ := searchRig(t)
	require.True(t, r.m.view.typing)

	r.clickText(t, "Geogaddi", 2)
	assert.False(t, r.m.view.typing, "the click moves the focus to the results")
	assert.Equal(t, searchPick{key: navidromeKey, kind: kindAlbum, index: 0}, r.m.view.search.cursor)

	col, row := r.cellOf(t, "Geogaddi", 2)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, searchPick{key: navidromeKey, kind: kindTrack, index: 0}, r.m.view.search.cursor)

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) == 1 && items[0].Title == "Dawn Chorus"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "Dawn Chorus", 2)
	r.doubleClick(t, col, row)
	assert.Equal(t, searchPick{key: navidromeKey, kind: kindTrack, index: 1}, r.m.view.search.cursor)
}

// TestSearchGroupZones covers a group's header: a click searches its source alone, and a click on
// the header while one source is searched searches every source again.
func TestSearchGroupZones(t *testing.T) {
	t.Parallel()

	r, fakes := searchRig(t)

	r.clickText(t, "Navidrome 4", 2)
	assert.Equal(t, navidromeKey, r.m.view.search.scope)

	_, limits := fakes.searchers[navidromeKey].asked()
	assert.Equal(t, []int{searchLimitAll, searchLimitOne}, limits)

	r.clickText(t, "Navidrome 4", 2)
	assert.Empty(t, r.m.view.search.scope)
}

// TestSettingsZones covers the Settings view: a click on a theme previews it, a double-click
// keeps it, the wheel moves the cursor and previews the theme under it, and a click on an
// appearance choice previews that appearance.
func TestSettingsZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "⚙ Settings", 0)

	settings := r.m.view.settings
	require.NotNil(t, settings)

	r.clickText(t, "Catppuccin Latte", 0)
	assert.Equal(t, focusThemes, settings.focus)
	assert.Equal(t, "Catppuccin Latte", settings.choices[settings.list.Cursor].theme.Name)
	assert.NotEqual(t, settings.kept, settings.pick, "the click previews the theme")

	col, row := r.cellOf(t, "Catppuccin Latte", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.NotEqual(t, "Catppuccin Latte", settings.choices[settings.list.Cursor].theme.Name, "the wheel moves the cursor")

	r.doubleClick(t, col, row)
	assert.Equal(t, settings.pick, settings.kept, "the double-click keeps the theme")
	assert.Equal(t, "Catppuccin Latte", settings.choices[settings.list.Cursor].theme.Name)

	_, choice := r.cellOf(t, "Auto", 0)
	col, row = r.cellIn(t, " Light ", choice, 0)
	r.click(t, col, row)
	assert.Equal(t, focusAppearance, settings.focus)
	assert.Equal(t, appearanceLight, settings.pick.mode)
	assert.Contains(t, r.rows()[choice], "Light")
}
