// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestClick covers clicks on the view's zones. A row moves the focus to the results and selects
// its result. A group's header scopes the search to its source and back to every source. The
// scope moves on to the next, and any other zone is left to the caller.
func TestClick(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	album := rowKey{key: designtest.SearchNavidromeKey, kind: kindAlbum, index: 0}

	cmd, ok := s.Click(RowZone{row: album})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, album, s.cursor)
	assert.False(t, s.Typing(), "the click moves the focus to the results")

	cmd, ok = s.Click(GroupZone{Key: designtest.SearchNavidromeKey})
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Equal(t, designtest.SearchNavidromeKey, s.scope)

	_, ok = s.Click(GroupZone{Key: designtest.SearchNavidromeKey})
	require.True(t, ok)
	assert.Empty(t, s.scope, "a header while one source is searched searches every source")

	_, ok = s.Click(ScopeZone{})
	require.True(t, ok)
	assert.Equal(t, "local", s.scope)

	_, ok = s.Click("elsewhere")
	assert.False(t, ok)
}

// TestDoubleClickAndScroll covers a double-click on a row, which selects and opens its result,
// and the wheel over a row, which moves the focus to the results and the cursor across them.
// Other zones are left to the caller.
func TestDoubleClickAndScroll(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	openAt(s, 30)

	album := rowKey{key: designtest.SearchNavidromeKey, kind: kindAlbum, index: 0}

	cmd, ok := s.DoubleClick(RowZone{row: album})
	require.True(t, ok)
	assert.Nil(t, cmd, "an album of a source no longer listed plays nothing")

	_, ok = s.DoubleClick(GroupZone{Key: designtest.SearchNavidromeKey})
	assert.False(t, ok, "a header opens nothing")

	s.FocusInput()

	_, ok = s.Scroll(RowZone{row: album}, keymap.Down)
	require.True(t, ok)
	assert.False(t, s.Typing())
	assert.Equal(t, kindTrack, s.cursor.kind)

	_, ok = s.Scroll(ScopeZone{}, keymap.Down)
	assert.False(t, ok)
}
