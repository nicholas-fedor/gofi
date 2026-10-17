// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
)

// TestFindKind covers the kind of match a find asks for on each view: the kind the view lists,
// and no find on the views that list no artists, albums or tracks.
func TestFindKind(t *testing.T) {
	t.Parallel()

	// tests lists each view with its kind, and whether it has a find.
	tests := []struct {
		open tab
		kind search.Kind
		ok   bool
	}{
		{open: tabAlbums, kind: search.KindAlbums, ok: true},
		{open: tabArtists, kind: search.KindArtists, ok: true},
		{open: tabTracks, kind: search.KindTracks, ok: true},
		{open: tabQueue, kind: search.KindAll, ok: false},
		{open: tabRadio, kind: search.KindAll, ok: false},
		{open: tabSources, kind: search.KindAll, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.open.title(), func(t *testing.T) {
			t.Parallel()

			kind, ok := findKind(tt.open)
			assert.Equal(t, tt.kind, kind)
			assert.Equal(t, tt.ok, ok)
		})
	}
}

// TestFind covers f on each list at 120x36 and 200x50: it opens the Search view with the input in
// focus, scoped to the active source and the list's kind, which the search box names, the source
// is asked and its answer keeps that kind alone, and esc goes back to the list with the search
// asking every kind of every source again.
func TestFind(t *testing.T) {
	t.Parallel()

	// tests lists each view's key with the view, its kind, the scope the box names, and the
	// heading and count of the one kind its results show.
	tests := []struct {
		scope, heading, count string
		key                   rune
		open                  tab
		kind                  search.Kind
	}{
		{key: '2', open: tabAlbums, kind: search.KindAlbums, scope: "Local · albums ▾", heading: "ALBUMS", count: "6"},
		{key: '1', open: tabArtists, kind: search.KindArtists, scope: "Local · artists ▾", heading: "ARTISTS", count: "1"},
		{key: '3', open: tabTracks, kind: search.KindTracks, scope: "Local · tracks ▾", heading: "TRACKS", count: "36"},
	}

	headings := []string{"ARTISTS", "ALBUMS", "TRACKS"}

	for _, size := range [][2]int{{120, 36}, {200, 50}} {
		for _, tt := range tests {
			t.Run(fmt.Sprintf("%s %dx%d", tt.open.title(), size[0], size[1]), func(t *testing.T) {
				t.Parallel()

				m, _, fakes := searchModel(t)
				fakes.searchers[sources.LocalKey].reply = answerWith(0, boardResults(), nil)

				drain(t, m, send(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]}))
				pressAndLoad(t, m, keyRune(tt.key))
				pressAndLoad(t, m, keyRune('f'))

				require.True(t, m.view.searching)
				assert.True(t, m.view.typing, "the input has focus")
				assert.Equal(t, sources.LocalKey, m.view.search.scope)
				assert.Equal(t, tt.kind, m.view.search.kind)
				assert.Contains(t, headerRow(m), tt.scope)

				typed(m, "boards")
				drain(t, m, send(m, searchTickMsg{gen: m.view.search.gen}))

				frame := plainFrame(m)
				assert.Contains(t, frame, "Local "+tt.count+" ")
				assert.Contains(t, frame, tt.heading+" "+tt.count)

				for _, heading := range headings {
					if heading != tt.heading {
						assert.NotContains(t, frame, heading+" ", "the find keeps one kind")
					}
				}

				pressAndLoad(t, m, keyCode(tea.KeyEscape))
				assert.False(t, m.view.searching, "esc goes back to the list")
				assert.Equal(t, tt.open, m.view.tab)
				assert.Empty(t, m.view.search.scope, "the scope from before the find comes back")
				assert.Equal(t, search.KindAll, m.view.search.kind)
			})
		}
	}
}

// TestFindNowhere covers f on a view with no find doing nothing.
func TestFindNowhere(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)

	for _, each := range []tab{tabQueue, tabRadio} {
		pressAndLoad(t, m, tabPress(each))
		pressAndLoad(t, m, keyRune('f'))
		assert.False(t, m.view.searching, "view %s has no find", each.title())
	}
}

// TestFindScopeKeys covers the scope keys in a find: [ and ] move along the sources and every
// source with the kind kept, left scopes it to every source with the kind kept, which half the
// box holds whole at 120 columns, and esc from the results, then from the input, brings back the
// scope the search had before the find.
func TestFindScopeKeys(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[sources.LocalKey].reply = answerWith(0, boardResults(), nil)

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	m.view.search.setScope(navidromeKey)

	pressAndLoad(t, m, keyRune('f'))
	typed(m, "boards")
	drain(t, m, send(m, searchTickMsg{gen: m.view.search.gen}))
	pressAndLoad(t, m, keyCode(tea.KeyTab))

	// steps lists each scope key with the scope the box names after it.
	steps := []struct {
		key   tea.KeyPressMsg
		scope string
	}{
		{key: keyRune(']'), scope: "Jellyfin · albums ▾"},
		{key: keyRune('['), scope: "Local · albums ▾"},
		{key: keyCode(tea.KeyLeft), scope: "all sources · albums ▾"},
		{key: keyRune('['), scope: "Plex · albums ▾"},
	}

	for _, step := range steps {
		pressAndLoad(t, m, step.key)
		assert.Contains(t, headerRow(m), step.scope, "after %q", step.key.String())
		assert.Equal(t, search.KindAlbums, m.view.search.kind)
	}

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	require.True(t, m.view.typing)
	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.searching)
	assert.Equal(t, navidromeKey, m.view.search.scope, "the scope from before the find comes back")
	assert.Equal(t, search.KindAll, m.view.search.kind)
}

// TestFindOverFind covers a find started while another holds its results, as one an artist was
// opened from does, keeping the scope from before the first, and ending a search that is no
// find changing nothing.
func TestFindOverFind(t *testing.T) {
	t.Parallel()

	s := newSearchState(t.Context(), idleMembers(t))
	s.setScope(navidromeKey)

	s.find(sources.LocalKey, search.KindAlbums)
	s.find(sources.LocalKey, search.KindTracks)
	assert.Equal(t, "Local", s.scopeName())
	assert.Equal(t, "tracks", s.kindName())

	s.endFind()
	assert.Equal(t, navidromeKey, s.scope)
	assert.Equal(t, search.KindAll, s.kind)

	s.endFind()
	assert.Equal(t, navidromeKey, s.scope, "a search that is no find stays")
}

// TestFindPlaylists covers f on the Playlists view: the find asks the view's source for
// playlists alone, which the search box names after the source, and its answer keeps the
// playlists, every one of them, as a search of one source shows. gofi's own playlists, which no
// search reaches, have no find.
func TestFindPlaylists(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModel(t, newFakePlaylists())

	youtube, ok := m.lineup.list[1].Searcher.(*fakeSearcher)
	require.True(t, ok)

	youtube.reply = answerWith(0, youtubeResults(), nil)

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyRune('f'))

	assert.Equal(t, search.KindPlaylists, m.view.search.kind)
	assert.Equal(t, boardYouTubeKey, m.view.search.scope)
	assert.Contains(t, headerRow(m), "YouTube · playlists ▾")

	typed(m, "teardrop")
	drain(t, m, send(m, searchTickMsg{gen: m.view.search.gen}))

	frame := plainFrame(m)
	assert.Contains(t, frame, "PLAYLISTS 10")
	assert.NotContains(t, frame, "VIDEOS")
	assert.Contains(t, frame, "Bristol Sound", "one source shows every playlist it found")

	own, _ := playlistsModelWith(t, ownLibrary(t))
	pressAndLoad(t, own, tabPress(tabPlaylists))
	assert.False(t, own.openFind(), "gofi's own playlists have no find")
}
