// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// newCompactModel builds an 80x24 model browsing the design albums, driven by a mock
// controller and a mock library with no expectations set.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model, with the albums loaded.
//   - *mocks.MockControls: the controller mock.
//   - *mocks.MockLibrary: the library mock.
func newCompactModel(t *testing.T) (*Model, *mocks.MockControls, *mocks.MockLibrary) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	ctrl, lib := mocks.NewMockControls(t), mocks.NewMockLibrary(t)
	m := NewModel(t.Context(), ctrl, &Options{
		Library:    lib,
		Themes:     themes,
		Theme:      "gofi",
		Appearance: "dark",
		Log:        zerolog.Nop(),
	})

	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(albumsMsg{err: nil, albums: designAlbums()})

	return m, ctrl, lib
}

// TestInitLoadsAlbums covers Init loading the albums and their total when there is a library.
func TestInitLoadsAlbums(t *testing.T) {
	t.Parallel()

	m, _, lib := newCompactModel(t)
	lib.EXPECT().Albums(mock.Anything).Return(designAlbums()[:1], nil).Once()

	cmd := m.Init()
	require.NotNil(t, cmd)

	m.Update(cmd())
	assert.Len(t, m.view.albums, 1)
	assert.Equal(t, 1, m.view.albumTotal, "the total follows the loaded albums")
}

// TestLoadFailureKeepsAlbums covers a failed load leaving the albums already shown.
func TestLoadFailureKeepsAlbums(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)
	m.Update(albumsMsg{err: errRefused, albums: nil})

	assert.Len(t, m.view.albums, designAlbumCount)
}

// TestBrowseKeys covers the tab keys switching tabs and the movement keys moving the album
// cursor, page keys included.
func TestBrowseKeys(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)
	page := compactListRows(24)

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
		press(t, m, step.key)
		assert.Equal(t, step.cursor, m.view.albumList.cursor, step.key.String())
	}

	press(t, m, keyRune('3'))
	assert.Equal(t, tabTracks, m.view.tab)

	press(t, m, keyRune('j'))
	assert.Equal(t, 0, m.view.albumList.cursor, "other tabs leave the album cursor alone")

	press(t, m, keyRune('2'))
	assert.Equal(t, tabAlbums, m.view.tab)
}

// TestAlbumActions covers enter playing the album under the cursor from its first track, a
// adding it to the queue, and a library failure being reported.
func TestAlbumActions(t *testing.T) {
	t.Parallel()

	m, ctrl, lib := newCompactModel(t)
	tracks := []library.Track{testTrack("/m/1.flac", "La femme d'argent")}
	items := []playback.Item{trackItem(&tracks[0], "local")}

	m.view.albumList.cursor = 2

	lib.EXPECT().AlbumTracks(mock.Anything, int64(0), "Air", "Moon Safari").Return(tracks, nil).Twice()
	ctrl.EXPECT().Play(mock.Anything, items, 0).Return(nil).Once()
	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()

	assert.Nil(t, press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter}))
	assert.Nil(t, press(t, m, keyRune('a')))

	lib.EXPECT().AlbumTracks(mock.Anything, int64(0), "Air", "Moon Safari").Return(nil, errRefused).Once()

	msg, ok := press(t, m, tea.KeyPressMsg{Code: tea.KeyEnter}).(errMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
}

// TestAlbumActionsNeedAnAlbum covers enter doing nothing without albums or without a library.
func TestAlbumActionsNeedAnAlbum(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)
	m.view.albums = nil
	assert.Nil(t, m.playAlbum())

	m.view.albums = designAlbums()
	m.opts.Library = nil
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
