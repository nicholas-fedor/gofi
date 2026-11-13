// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// newCompactModel builds an 80x24 model browsing the design albums of the local files, with the
// first page loaded. A mock controller with no expectations set drives it. A second source, a
// server, follows the local files.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock.
//   - *fakeBrowser: the browser of the local files.
func newCompactModel(t *testing.T) (*Model, *mocks.MockControls, *fakeBrowser) {
	t.Helper()

	files := listingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.listing = library.BoardAlbums()

	m, ctrl := browsingModel(t, files, listingBrowser("server:1", 30, 30))

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	return m, ctrl, files
}

// TestBrowseKeys covers the tab keys switching tabs and the movement keys moving the album cursor,
// page keys included. The end key reaches the last album of the total. A tab that lists no source
// leaves the album cursor and the source alone.
func TestBrowseKeys(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)
	page := 13 // The rows the Albums panel lists at 80x24.

	// steps lists each key with where the cursor should be after it.
	steps := []struct {
		key    tea.KeyPressMsg
		cursor int
	}{
		{keyRune('j'), 1},
		{tea.KeyPressMsg{Code: tea.KeyDown}, 2},
		{keyRune('k'), 1},
		{tea.KeyPressMsg{Code: tea.KeyPgDown}, 1 + page},
		{tea.KeyPressMsg{Code: tea.KeyPgUp}, 1},
		{keyRune('G'), library.AlbumsCount - 1},
		{keyRune('j'), library.AlbumsCount - 1},
		{keyRune('g'), 0},
		{keyRune('k'), 0},
	}

	for _, step := range steps {
		pressAndLoad(t, m, step.key)
		assert.Equal(t, step.cursor, m.view.albums.Cursor(), step.key.String())
	}

	press(t, m, tabPress(panelview.TabQueue))
	assert.Equal(t, panelview.TabQueue, m.view.tab)

	press(t, m, keyRune('j'))
	assert.Equal(t, 0, m.view.albums.Cursor(), "other tabs leave the album cursor alone")

	assert.Nil(t, press(t, m, keyRune(']')), "the Queue tab keeps the source")
	assert.Equal(t, localName, m.view.albums.Source())

	press(t, m, keyRune('2'))
	assert.Equal(t, panelview.TabAlbums, m.view.tab)
}

// TestSwitchSource covers ] and [ moving between the sources and listing each from its first
// album, and a single source having nowhere to switch to.
func TestSwitchSource(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune(']'))

	assert.Equal(t, "server 1", m.view.albums.Source())
	assert.Equal(t, 0, m.view.albums.Cursor())

	length, _ := m.view.albums.Length()
	assert.Equal(t, 30, length)

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, localName, m.view.albums.Source())

	alone, _ := browsingModel(t, listingBrowser(source.LocalKey, 5, 5))
	_, gen := alone.lineup.Generation()

	assert.Nil(t, alone.browse("]"))

	_, after := alone.lineup.Generation()
	assert.Equal(t, gen, after, "a single source keeps its generation")
}

// TestRefreshSource covers ctrl+r emptying the listing and moving the cursor to the top. It asks
// for the first page again in a new generation. The page asked for before the refresh is canceled.
// Neither its own late answer nor a page that carries the old generation lands.
func TestRefreshSource(t *testing.T) {
	t.Parallel()

	files := listingBrowser(source.LocalKey, 40, 40)
	cached := &refreshingBrowser{fakeBrowser: files, refreshes: 0}
	m, _ := browsingModel(t, files)
	editSource(m, 0, func(src *source.Connection) {
		src.Browser = cached
		*src = withCapabilities(*src)
	})

	_, old := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	require.NotNil(t, old)

	_, gen := m.lineup.Generation()
	clickAlbums(t, m.view.albums, albumsview.RowZone{Index: 5})

	_, fresh := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	require.NotNil(t, fresh)

	_, next := m.lineup.Generation()
	assert.Equal(t, gen+1, next, "ctrl+r starts a new generation")
	assert.Equal(t, 1, cached.refreshes, "ctrl+r empties the source's cache")
	assert.Equal(t, 0, m.view.albums.Cursor())

	stale := old()
	require.ErrorIs(t, files.albumCtxErrs[0], context.Canceled, "the refresh canceled the old request")

	_, cmd := m.Update(stale)
	assert.Nil(t, cmd)

	length, more := m.view.albums.Length()
	assert.Zero(t, length, "no page from before the refresh landed")
	assert.True(t, more)

	drain(t, m, fresh)

	length, more = m.view.albums.Length()
	assert.Equal(t, 40, length)
	assert.False(t, more)
	assert.Equal(t, []int{0, 0}, files.offsets())
}

// TestRefreshRetriesFailure covers ctrl+r as the retry of a listing that failed. The error row
// goes, and the first page is asked for again. Its success marks the source connected.
func TestRefreshRetriesFailure(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(source.LocalKey, 40, 40), listingBrowser("server:1", 30, 30)
	server.err = errRefused

	m, _ := browsingModel(t, files, server)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)
	pressAndLoad(t, m, keyRune(']'))

	require.Contains(t, m.View().Content, "load failed")

	src, ok := m.lineup.Active()
	require.True(t, ok)
	require.Equal(t, source.StatusOffline, src.Status)

	server.err = nil

	pressAndLoad(t, m, tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})

	assert.NotContains(t, m.View().Content, "load failed")
	assert.Len(t, server.queries, 2, "the refresh asks again")

	src, ok = m.lineup.Active()
	require.True(t, ok)
	assert.Equal(t, source.StatusConnected, src.Status)
}
