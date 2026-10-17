// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// detailModel builds a 120x36 model over the board's local albums and a server, with the local
// files listing Mezzanine's tracks for any album and its first page loaded.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
//   - *fakeBrowser: the local files' browser.
func detailModel(t *testing.T) (*Model, *mocks.MockControls, *fakeBrowser) {
	t.Helper()

	files := listingBrowser(sources.LocalKey, 0, designAlbumCount)
	files.listing = designAlbums()
	files.tracks = detailTracks()

	m, ctrl := browsingModel(t, files, listingBrowser("server:1", 30, 30))
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m, ctrl, files
}

// TestAlbumDetailInModel covers the album detail in the model: enter on an album opens it under
// the breadcrumb Albums › title and loads its tracks, enter plays from the track under the
// cursor, a adds that track and A the whole album, and esc goes back to the album list where it
// was.
func TestAlbumDetailInModel(t *testing.T) {
	t.Parallel()

	m, ctrl, files := detailModel(t)
	items := sources.QueueItems(detailTracks())

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items[1:2]).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	require.NotNil(t, m.view.shelf.detail)
	assert.Equal(t, []string{"1"}, files.refs, "the detail loads Dummy, the album under the cursor")

	rows := splitFrame(m)
	assert.Contains(t, rows[0], "gofi › Albums › Dummy")
	assert.Contains(t, rows[fullTop], "╭─ Dummy ─")
	assert.Contains(t, plainFrame(m), "Dissolved Girl")

	for _, key := range []tea.KeyPressMsg{keyRune('j'), keyCode(tea.KeyEnter), keyRune('a'), keyRune('A')} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.Nil(t, m.view.shelf.detail)
	assert.Equal(t, 1, m.view.shelf.albumList.Cursor, "the list keeps its cursor")
	assert.Contains(t, splitFrame(m)[0], "gofi › Albums ")
}

// TestAlbumDetailCloses covers the album detail closing on a tab key, the Albums key included,
// and on a source switch, which also drops its late tracks, while the keys of the album list,
// such as the source menu key, wait for it to close.
func TestAlbumDetailCloses(t *testing.T) {
	t.Parallel()

	m, _, _ := detailModel(t)

	open := func() {
		t.Helper()

		_, cmd := m.Update(keyCode(tea.KeyEnter))
		require.NotNil(t, m.view.shelf.detail)
		drain(t, m, cmd)
	}

	open()
	pressAndLoad(t, m, tabPress(tabQueue))
	assert.Nil(t, m.view.shelf.detail, "another view closes the detail")

	pressAndLoad(t, m, keyRune('2'))
	open()
	pressAndLoad(t, m, keyRune('2'))
	assert.Nil(t, m.view.shelf.detail, "the Albums key goes back to the list")

	open()
	pressAndLoad(t, m, ctrlKey('s'))
	assert.False(t, m.view.menu.open, "the source menu waits for the detail to close")

	_, late := m.Update(keyCode(tea.KeyEnter))
	require.NotNil(t, late)
	drain(t, m, send(m, keyCode(tea.KeyEscape)))

	_, late = m.Update(keyCode(tea.KeyEnter))
	pressAndLoad(t, m, keyRune(']'))
	assert.Nil(t, m.view.shelf.detail, "a source switch closes the detail")
	assert.Equal(t, "server 1", m.view.shelf.source)

	msg, ok := late().(albumTracksMsg)
	require.True(t, ok)

	m.Update(msg)
	assert.Nil(t, m.view.shelf.detail, "the late tracks open nothing")
}

// TestAlbumDetailRefresh covers ctrl+r while the detail shows: the source's listing and the
// album's tracks load again in a new generation, and an answer from the old one is dropped.
func TestAlbumDetailRefresh(t *testing.T) {
	t.Parallel()

	m, _, files := detailModel(t)

	_, stale := m.Update(keyCode(tea.KeyEnter))
	require.NotNil(t, stale)

	_, gen := m.lineup.generation()

	pressAndLoad(t, m, ctrlKey('r'))

	_, after := m.lineup.generation()
	assert.Greater(t, after, gen)
	assert.Equal(t, []string{"0"}, files.refs, "the refresh loads the album again")
	assert.True(t, m.view.shelf.detail.loaded)

	msg, ok := stale().(albumTracksMsg)
	require.True(t, ok)
	assert.Equal(t, gen, msg.gen)

	msg.err, msg.tracks = errRefused, nil
	m.Update(msg)
	assert.True(t, m.view.shelf.detail.loaded, "the old generation's answer is dropped")
	assert.NoError(t, m.view.shelf.detail.err)
}

// TestAlbumDetailReports covers the tracks the detail loads setting the status of their source,
// with a failure marking it offline and showing the failure row.
func TestAlbumDetailReports(t *testing.T) {
	t.Parallel()

	m, _, files := detailModel(t)
	files.err = errRefused

	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, StatusOffline, src.Status)
	require.ErrorIs(t, m.view.shelf.detail.err, errRefused)
	assert.Contains(t, plainFrame(m), style.GlyphFailed+table.FailedCopy)

	m.view.shelf.detail = nil
	assert.Nil(t, m.reloadDetail(), "no detail, nothing to reload")
}

// splitFrame returns the rows of the model's frame as plain text.
//
// Parameters:
//   - m: the model.
//
// Returns:
//   - []string: the rows.
func splitFrame(m *Model) []string {
	return strings.Split(plainFrame(m), "\n")
}
