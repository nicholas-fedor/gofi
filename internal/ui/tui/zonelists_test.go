// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// TestPlaylistZones covers the rows and the cards of the Playlists view: a click selects a
// playlist, the wheel moves the cursor, and a double-click opens its detail.
func TestPlaylistZones(t *testing.T) {
	t.Parallel()

	lister := newFakePlaylists()
	m, _ := playlistsModel(t, lister)
	pressAndLoad(t, m, tabPress(tabPlaylists))

	drain(t, m, playlistRowZone{index: 1}.click(m))
	assert.Equal(t, 1, m.view.lists.list.Cursor)

	drain(t, m, playlistRowZone{index: 1}.scroll(m, keymap.Down))
	assert.Equal(t, 2, m.view.lists.list.Cursor)

	cmd, ok := m.gridKey(albumsview.ViewToggleKey)
	require.True(t, ok)
	drain(t, m, cmd)
	require.True(t, m.view.lists.grid.On())

	drain(t, m, playlistCardZone{index: 0}.click(m))
	assert.Equal(t, 0, m.view.lists.list.Cursor)

	drain(t, m, playlistCardZone{index: 0}.scroll(m, keymap.Down))
	assert.Equal(t, 0, m.view.lists.list.Cursor, "the three playlists fill one card row")

	drain(t, m, playlistCardZone{index: 0}.open(m))
	require.NotNil(t, m.view.lists.detail)
	assert.Equal(t, 0, m.view.lists.list.Cursor)

	m.view.lists.detail = nil

	cmd, ok = m.gridKey(albumsview.ViewToggleKey)
	require.True(t, ok)
	drain(t, m, cmd)
	assert.False(t, m.view.lists.grid.On())

	drain(t, m, playlistRowZone{index: 1}.open(m))
	require.NotNil(t, m.view.lists.detail)
	assert.Equal(t, 1, m.view.lists.list.Cursor)
}
