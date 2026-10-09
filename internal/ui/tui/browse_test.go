// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// newCompactModel builds an 80x24 model browsing the design albums of the local files, with
// the first page loaded, driven by a mock controller with no expectations set. A second source,
// a server, follows the local files.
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

	files := listingBrowser(local.Name, 0, designAlbumCount)
	files.listing = designAlbums()

	m, ctrl := browsingModel(t, files, listingBrowser("server:1", 30, 30))

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	return m, ctrl, files
}

// TestBrowseKeys covers the tab keys switching tabs and the movement keys moving the album
// cursor, page keys included, with the end key reaching the last album of the total.
func TestBrowseKeys(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)
	page := compactListRows(24)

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
		{keyRune('G'), designAlbumCount - 1},
		{keyRune('j'), designAlbumCount - 1},
		{keyRune('g'), 0},
		{keyRune('k'), 0},
	}

	for _, step := range steps {
		pressAndLoad(t, m, step.key)
		assert.Equal(t, step.cursor, m.view.albumList.cursor, step.key.String())
	}

	press(t, m, keyRune('3'))
	assert.Equal(t, tabTracks, m.view.tab)

	press(t, m, keyRune('j'))
	assert.Equal(t, 0, m.view.albumList.cursor, "other tabs leave the album cursor alone")

	assert.Nil(t, press(t, m, keyRune(']')), "other tabs keep the source")
	assert.Equal(t, localName, m.view.source)

	press(t, m, keyRune('2'))
	assert.Equal(t, tabAlbums, m.view.tab)
}

// TestEndKeyLoadsLastPage covers G with a known total moving the cursor to the last album and
// asking for the one page that holds it, skipping the pages between.
func TestEndKeyLoadsLastPage(t *testing.T) {
	t.Parallel()

	files := listingBrowser(local.Name, 1090, 1090)
	m, _ := browsingModel(t, files)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)

	last, ok := m.view.albums.lastPage()
	require.True(t, ok)
	assert.Equal(t, 10, last)

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, 1089, m.view.albumList.cursor)
	assert.Equal(t, []int{0, 1000}, files.offsets(), "one request, at the last offset")

	_, ok = m.view.albums.row(1089)
	assert.True(t, ok)
}

// TestSwitchSource covers ] and [ moving between the sources and listing each from its first
// album, and a single source having nowhere to switch to.
func TestSwitchSource(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune(']'))

	assert.Equal(t, "server 1", m.view.source)
	assert.Equal(t, list{cursor: 0, offset: 0}, m.view.albumList)

	length, _ := m.view.albums.length()
	assert.Equal(t, 30, length)

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, localName, m.view.source)

	alone, _ := browsingModel(t, listingBrowser(local.Name, 5, 5))
	_, gen := alone.lineup.generation()

	assert.Nil(t, alone.browse("]"))

	_, after := alone.lineup.generation()
	assert.Equal(t, gen, after, "a single source keeps its generation")
}

// TestAlbumActions covers enter playing the album under the cursor from its first track and a
// adding it to the queue, both under the root context, so a source switch after the key press
// does not cancel them. A failure to list the tracks comes back as an errMsg.
func TestAlbumActions(t *testing.T) {
	t.Parallel()

	m, ctrl, files := newCompactModel(t)
	files.tracks = []sources.Track{{
		Source: local.Name, Ref: "/m/1.flac", Title: "La femme d'argent", Artist: "Air", Album: "Moon Safari",
		Year: 1998, Duration: mmss(7, 11),
	}}
	items := []playback.Item{files.tracks[0].Item()}

	m.view.albumList.cursor = 2

	ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()
	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()

	_, play := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, add := m.Update(keyRune('a'))

	require.NotNil(t, play)
	require.NotNil(t, add)

	pressAndLoad(t, m, keyRune(']'))

	assert.Nil(t, play())
	assert.Nil(t, add())
	assert.Equal(t, []string{"2", "2"}, files.refs, "Moon Safari is the third album")
	assert.Equal(t, []error{nil, nil}, files.trackCtxErrs, "the switch canceled neither")

	pressAndLoad(t, m, keyRune('['))

	m.view.albumList.cursor = 2
	files.err = errRefused

	msg, ok := press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter}).(errMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
}

// TestAlbumActionsNeedAnAlbum covers enter and a doing nothing while the row under the cursor
// has not loaded.
func TestAlbumActionsNeedAnAlbum(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(local.Name, 5, 5))

	assert.Nil(t, m.playAlbum())
	assert.Nil(t, m.addAlbum())
}

// TestMoved covers cursor movement clamping to the list.
func TestMoved(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                       string
		key                        string
		cursor, count, page, wants int
	}{
		{name: "down", key: "j", cursor: 0, count: 3, page: 0, wants: 1},
		{name: "down at the end", key: "down", cursor: 2, count: 3, page: 0, wants: 2},
		{name: "up at the top", key: "up", cursor: 0, count: 3, page: 0, wants: 0},
		{name: "end", key: "end", cursor: 0, count: 3, page: 0, wants: 2},
		{name: "home", key: "home", cursor: 2, count: 3, page: 0, wants: 0},
		{name: "page down past the end", key: "pgdown", cursor: 1, count: 3, page: 10, wants: 2},
		{name: "page up past the top", key: "pgup", cursor: 1, count: 3, page: 10, wants: 0},
		{name: "empty list", key: "j", cursor: 4, count: 0, page: 0, wants: 0},
		{name: "other key clamps", key: "x", cursor: 9, count: 3, page: 0, wants: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.wants, moved(tt.cursor, tt.count, tt.page, tt.key))
		})
	}
}
