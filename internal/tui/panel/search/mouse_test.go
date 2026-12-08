// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/search/results"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestClick covers clicks on the view's zones. A row moves the focus to the results and selects
// its result. A group's header scopes the search to its source and back to every source. The
// scope moves on to the next, and any other zone is left to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	album := rowOf(t, s, library.SearchNavidromeKey, "ALBUMS", 0)

	cmd, ok := s.Click(results.RowZone{Row: album})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, album, selected(s))
	assert.False(t, s.Typing(), "the click moves the focus to the results")

	cmd, ok = s.Click(results.GroupZone{Key: library.SearchNavidromeKey})
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Equal(t, library.SearchNavidromeKey, s.list.Scope())

	_, ok = s.Click(results.GroupZone{Key: library.SearchNavidromeKey})
	require.True(t, ok)
	assert.Empty(t, s.list.Scope(), "a header while one source is searched searches every source")

	_, ok = s.Click(scopeZone{})
	require.True(t, ok)
	assert.Equal(t, "local", s.list.Scope())

	_, ok = s.Click("elsewhere")
	assert.False(t, ok)
}

// TestContext covers a right click on a track the search found selecting it, as a click does, and
// giving the track's title with Play and Add to queue. An album found and a zone that is no row
// give no menu.
func TestContext(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	track := rowOf(t, s, library.SearchNavidromeKey, "TRACKS", 0)

	own, cmd, ok := s.Context(results.RowZone{Row: track})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, track, selected(s))
	assert.False(t, s.Typing(), "the right click moves the focus to the results")

	found, _ := s.list.FocusedTrack()
	assert.Equal(t, view.ContextMenu{Title: found.Title, Entries: view.PlayEntries()}, own)

	album := rowOf(t, s, library.SearchNavidromeKey, "ALBUMS", 0)
	_, _, ok = s.Context(results.RowZone{Row: album})
	assert.False(t, ok, "an album has no menu yet")

	_, _, ok = s.Context(scopeZone{})
	assert.False(t, ok)
}

// TestDoubleClickAndScroll covers a double-click on a row, which selects and opens its result.
// It also covers the wheel over a row, which moves the focus to the results and scrolls them with
// the cursor left on its result. Other zones are left to the caller.
func TestDoubleClickAndScroll(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	album := rowOf(t, s, library.SearchNavidromeKey, "ALBUMS", 0)

	cmd, ok := s.DoubleClick(results.RowZone{Row: album})
	require.True(t, ok)
	assert.Nil(t, cmd, "an album of a source no longer listed plays nothing")

	_, ok = s.DoubleClick(results.GroupZone{Key: library.SearchNavidromeKey})
	assert.False(t, ok, "a header opens nothing")

	s.FocusInput()

	_, ok = s.Scroll(results.RowZone{Row: album}, keymap.Down)
	require.True(t, ok)
	assert.False(t, s.Typing())
	assert.Equal(t, "album", selectedKind(s))

	_, ok = s.Scroll(scopeZone{}, keymap.Down)
	assert.False(t, ok)
}

// TestCursorZone covers the zone the menu key opens a menu at: the row of the result under the
// cursor.
func TestCursorZone(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	track := rowOf(t, s, library.SearchNavidromeKey, "TRACKS", 0)

	_, _, ok := s.Context(results.RowZone{Row: track})
	require.True(t, ok)
	assert.Equal(t, results.RowZone{Row: track}, s.CursorZone())
}
