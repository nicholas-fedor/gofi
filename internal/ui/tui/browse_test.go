// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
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
// cursor, page keys included, with the end key reaching the last album of the total. A tab that
// lists no source leaves the album cursor and the source alone.
func TestBrowseKeys(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)
	page := listRows(24)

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
		assert.Equal(t, step.cursor, m.view.shelf.albumList.cursor, step.key.String())
	}

	press(t, m, keyRune('4'))
	assert.Equal(t, tabQueue, m.view.tab)

	press(t, m, keyRune('j'))
	assert.Equal(t, 0, m.view.shelf.albumList.cursor, "other tabs leave the album cursor alone")

	assert.Nil(t, press(t, m, keyRune(']')), "the Queue tab keeps the source")
	assert.Equal(t, localName, m.view.shelf.source)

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

	last, ok := m.view.shelf.albums.lastPage()
	require.True(t, ok)
	assert.Equal(t, 10, last)

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, 1089, m.view.shelf.albumList.cursor)
	assert.Equal(t, []int{0, 1000}, files.offsets(), "one request, at the last offset")

	_, ok = m.view.shelf.albums.row(1089)
	assert.True(t, ok)
}

// TestSwitchSource covers ] and [ moving between the sources and listing each from its first
// album, and a single source having nowhere to switch to.
func TestSwitchSource(t *testing.T) {
	t.Parallel()

	m, _, _ := newCompactModel(t)

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune(']'))

	assert.Equal(t, "server 1", m.view.shelf.source)
	assert.Equal(t, list{cursor: 0, offset: 0}, m.view.shelf.albumList)

	length, _ := m.view.shelf.albums.length()
	assert.Equal(t, 30, length)

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, localName, m.view.shelf.source)

	alone, _ := browsingModel(t, listingBrowser(local.Name, 5, 5))
	_, gen := alone.lineup.generation()

	assert.Nil(t, alone.browse("]"))

	_, after := alone.lineup.generation()
	assert.Equal(t, gen, after, "a single source keeps its generation")
}

// TestAlbumActions covers A and a adding the album under the cursor to the queue, both under
// the root context, so a source switch after the key press does not cancel them. Each delivers a tracksMsg with the source and the generation of the key
// press. A failure to list the tracks comes back as its load error.
func TestAlbumActions(t *testing.T) {
	t.Parallel()

	m, ctrl, files := newCompactModel(t)
	files.tracks = []sources.Track{{
		Source: local.Name, Ref: "/m/1.flac", Title: "La femme d'argent", Artist: "Air", Album: "Moon Safari",
		Year: 1998, Duration: mmss(7, 11),
	}}
	items := albumQueue(files.tracks)

	m.view.shelf.albumList.cursor = 2

	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Twice()

	_, gen := m.lineup.generation()
	_, play := m.Update(keyRune('A'))
	_, add := m.Update(keyRune('a'))

	require.NotNil(t, play)
	require.NotNil(t, add)

	pressAndLoad(t, m, keyRune(']'))

	done := tracksMsg{loadErr: nil, playErr: nil, key: local.Name, gen: gen}
	assert.Equal(t, done, play())
	assert.Equal(t, done, add())
	assert.Equal(t, []string{"2", "2"}, files.refs, "Moon Safari is the third album")
	assert.Equal(t, []error{nil, nil}, files.trackCtxErrs, "the switch canceled neither")

	pressAndLoad(t, m, keyRune('['))

	m.view.shelf.albumList.cursor = 2
	files.err = errRefused

	msg, ok := press(t, m, keyRune('a')).(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.loadErr, errRefused)
	require.NoError(t, msg.playErr)
}

// TestRefreshSource covers ctrl+r emptying the listing, moving the cursor to the top and asking
// for the first page again in a new generation. The page asked for before the refresh is
// canceled, and neither its own late answer nor a page that carries the old generation lands.
func TestRefreshSource(t *testing.T) {
	t.Parallel()

	files := listingBrowser(local.Name, 40, 40)
	cached := &refreshingBrowser{fakeBrowser: files, refreshes: 0}
	m, _ := browsingModel(t, files)
	m.lineup.list[0].Browser = cached

	_, old := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	require.NotNil(t, old)

	_, gen := m.lineup.generation()
	m.view.shelf.albumList.cursor = 5

	_, fresh := m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	require.NotNil(t, fresh)

	_, next := m.lineup.generation()
	assert.Equal(t, gen+1, next, "ctrl+r starts a new generation")
	assert.Equal(t, 1, cached.refreshes, "ctrl+r empties the source's cache")
	assert.Equal(t, list{cursor: 0, offset: 0}, m.view.shelf.albumList)

	stale := old()
	require.ErrorIs(t, files.albumCtxErrs[0], context.Canceled, "the refresh canceled the old request")

	for _, msg := range []tea.Msg{
		stale,
		albumPageMsg{err: nil, key: local.Name, page: listingPage(files.listing, 0, 40), index: 0, gen: gen},
	} {
		_, cmd := m.Update(msg)
		assert.Nil(t, cmd)
	}

	length, more := m.view.shelf.albums.length()
	assert.Zero(t, length, "no page from before the refresh landed")
	assert.True(t, more)

	drain(t, m, fresh)

	length, more = m.view.shelf.albums.length()
	assert.Equal(t, 40, length)
	assert.False(t, more)
	assert.Equal(t, []int{0, 0}, files.offsets())
}

// TestRefreshRetriesFailure covers ctrl+r as the retry of a listing that failed: the error row
// goes, the first page is asked for again, and its success marks the source connected.
func TestRefreshRetriesFailure(t *testing.T) {
	t.Parallel()

	files, server := listingBrowser(local.Name, 40, 40), listingBrowser("server:1", 30, 30)
	server.err = errRefused

	m, _ := browsingModel(t, files, server)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)
	pressAndLoad(t, m, keyRune(']'))

	require.Contains(t, m.View().Content, "load failed")

	src, ok := m.lineup.active()
	require.True(t, ok)
	require.Equal(t, StatusOffline, src.Status)

	server.err = nil

	pressAndLoad(t, m, tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})

	require.NoError(t, m.view.shelf.albums.err)
	assert.NotContains(t, m.View().Content, "load failed")
	assert.Len(t, server.queries, 2, "the refresh asks again")

	src, ok = m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, StatusConnected, src.Status)
}

// TestAlbumActionsNeedAnAlbum covers enter and a doing nothing while the row under the cursor
// has not loaded.
func TestAlbumActionsNeedAnAlbum(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(local.Name, 5, 5))

	assert.Nil(t, m.openDetail())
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

// TestTrackReports covers loading an album's tracks for play or add setting the status of its
// source, and the toasts the outcome shows. A failure of the controller call after a good load
// still marks the source connected, and a canceled load or one from an old generation sets no
// status. Each failure but the canceled load shows an error toast, and refused credentials warn
// that the source needs signing in to, with the warning's timer.
func TestTrackReports(t *testing.T) {
	t.Parallel()

	// tests lists each outcome with the status the source should end up with.
	tests := []struct {
		// loadErr is the error of the load.
		loadErr error
		// playErr is the error of the controller call.
		playErr error
		// name names the case.
		name string
		// toasts are the titles of the toasts shown after it, oldest first.
		toasts []string
		// want is the status the source should end with.
		want Status
		// stale is whether the outcome carries the generation before the current one.
		stale bool
	}{
		{name: "loaded", want: StatusConnected},
		{
			name: "loaded and refused by the controller", playErr: errRefused, want: StatusConnected,
			toasts: []string{toastPlayTitle},
		},
		{
			name: "refused credentials", loadErr: fmt.Errorf("load album: %w", remote.ErrSignIn), want: StatusSignIn,
			toasts: []string{toastAlbumTitle, localName + toastSignInSuffix},
		},
		{
			name: "unreachable", loadErr: fmt.Errorf("load album: %w", errRefused), want: StatusOffline,
			toasts: []string{toastAlbumTitle},
		},
		{name: "canceled", loadErr: fmt.Errorf("load album: %w", context.Canceled), want: StatusUnchecked},
		{name: "old generation", loadErr: errRefused, stale: true, want: StatusUnchecked, toasts: []string{toastAlbumTitle}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _ := browsingModel(t, listingBrowser(local.Name, 5, 5))

			_, gen := m.lineup.generation()
			if tt.stale {
				m.lineup.bump()
			}

			_, cmd := m.Update(tracksMsg{loadErr: tt.loadErr, playErr: tt.playErr, key: local.Name, gen: gen})
			assert.Equal(t, tt.want == StatusSignIn, cmd != nil, "only the warning has a timer")
			assert.Equal(t, tt.toasts, titlesOf(&m.view.toasts))

			src, ok := m.lineup.active()
			require.True(t, ok)
			assert.Equal(t, tt.want, src.Status)
		})
	}
}
