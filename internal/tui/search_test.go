// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestFindKind covers the kind of match a find asks for on each view: the kind the view lists,
// and no find on the views that list no artists, albums or tracks.
func TestFindKind(t *testing.T) {
	t.Parallel()

	// tests lists each view with its kind, and whether it has a find.
	tests := []struct {
		open panelview.TabNumber
		kind catalog.Kind
		ok   bool
	}{
		{open: panelview.TabAlbums, kind: catalog.KindAlbums, ok: true},
		{open: panelview.TabArtists, kind: catalog.KindArtists, ok: true},
		{open: panelview.TabTracks, kind: catalog.KindTracks, ok: true},
		{open: panelview.TabQueue, kind: catalog.KindAll, ok: false},
		{open: panelview.TabRadio, kind: catalog.KindAll, ok: false},
		{open: panelview.TabSources, kind: catalog.KindAll, ok: false},
	}

	for _, tt := range tests {
		t.Run(titleOf(tt.open), func(t *testing.T) {
			t.Parallel()

			vw := view{tabs: tabSpecs()}
			kind, ok := vw.findKind(tt.open)
			assert.Equal(t, tt.kind, kind)
			assert.Equal(t, tt.ok, ok)
		})
	}
}

// TestFind covers f on each list at 120x36 and 200x50. It opens the Search view with the input in
// focus, scoped to the active source and the list's kind, which the search box names. The source is
// asked, and its answer keeps that kind alone. Esc goes back to the list with the search asking
// every kind of every source again.
func TestFind(t *testing.T) {
	t.Parallel()

	// tests lists each view's key with the view, its kind, the scope the box names, and the
	// heading and count of the one kind its results show.
	tests := []struct {
		scope, heading, count string
		key                   rune
		open                  panelview.TabNumber
		kind                  catalog.Kind
	}{
		{key: '2', open: panelview.TabAlbums, kind: catalog.KindAlbums, scope: "Local · albums ▾", heading: "ALBUMS", count: "6"},
		{key: '1', open: panelview.TabArtists, kind: catalog.KindArtists, scope: "Local · artists ▾", heading: "ARTISTS", count: "1"},
		{key: '3', open: panelview.TabTracks, kind: catalog.KindTracks, scope: "Local · tracks ▾", heading: "TRACKS", count: "36"},
	}

	headings := []string{"ARTISTS", "ALBUMS", "TRACKS"}

	for _, size := range [][2]int{{120, 36}, {200, 50}} {
		for _, tt := range tests {
			t.Run(fmt.Sprintf("%s %dx%d", titleOf(tt.open), size[0], size[1]), func(t *testing.T) {
				t.Parallel()

				m, _, fakes := searchModel(t)
				fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

				drain(t, m, send(m, tea.WindowSizeMsg{Width: size[0], Height: size[1]}))
				pressAndLoad(t, m, keyRune(tt.key))
				pressAndLoad(t, m, keyRune('f'))

				require.True(t, m.view.search.Showing())
				assert.True(t, m.view.search.Typing(), "the input has focus")
				assert.Contains(t, headerRow(m), tt.scope)

				drain(t, m, typed(m, "boards"))

				frame := plainFrame(m)
				assert.Contains(t, frame, "Local "+tt.count+" ")
				assert.Contains(t, frame, tt.heading+" "+tt.count)

				for _, heading := range headings {
					if heading != tt.heading {
						assert.NotContains(t, frame, heading+" ", "the find keeps one kind")
					}
				}

				pressAndLoad(t, m, keyCode(tea.KeyEscape))
				assert.False(t, m.view.search.Showing(), "esc goes back to the list")
				assert.Equal(t, tt.open, m.view.tab)

				pressAndLoad(t, m, keyRune('/'))
				assert.Contains(t, headerRow(m), "all sources ▾", "the scope from before the find comes back")
				assert.NotContains(t, headerRow(m), " · ", "the search asks every kind again")
			})
		}
	}
}

// TestFindNowhere covers f on a view with no find doing nothing.
func TestFindNowhere(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)

	for _, each := range []panelview.TabNumber{panelview.TabQueue, panelview.TabRadio} {
		pressAndLoad(t, m, tabPress(each))
		pressAndLoad(t, m, keyRune('f'))
		assert.False(t, m.view.search.Showing(), "view %s has no find", titleOf(each))
	}
}

// TestFindScopeKeys covers the scope keys in a find. [ and ] move along the sources and every
// source with the kind kept. Left scopes the find to every source with the kind kept, which half
// the box holds whole at 120 columns. Esc from the results, then from the input, brings back the
// scope the search had before the find.
func TestFindScopeKeys(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	m.view.search.Click(searchview.GroupZone{Key: navidromeKey})

	pressAndLoad(t, m, keyRune('f'))
	drain(t, m, typed(m, "boards"))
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
	}

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	require.True(t, m.view.search.Typing())
	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.search.Showing())

	pressAndLoad(t, m, keyRune('/'))
	assert.Contains(t, headerRow(m), "Navidrome ▾", "the scope from before the find comes back")
	assert.NotContains(t, headerRow(m), " · ", "the search asks every kind again")
}

// TestFindPlaylists covers f on the Playlists view. The find asks the view's source for playlists
// alone, which the search box names after the source. Its answer keeps every one of the playlists,
// as a search of one source shows. gofi's own playlists, which no search reaches, have no find.
func TestFindPlaylists(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModel(t, newFakePlaylists())

	youtube, ok := m.follower.All()[1].Searcher.(*library.Searcher)
	require.True(t, ok)

	youtube.Reply = library.AnswerWith(0, library.YouTubeSearchResults(), nil)

	pressAndLoad(t, m, tabPress(panelview.TabPlaylists))
	pressAndLoad(t, m, keyRune('f'))

	assert.Contains(t, headerRow(m), "YouTube · playlists ▾")

	drain(t, m, typed(m, "teardrop"))

	frame := plainFrame(m)
	assert.Contains(t, frame, "PLAYLISTS 10")
	assert.NotContains(t, frame, "VIDEOS")
	assert.Contains(t, frame, "Bristol Sound", "one source shows every playlist it found")

	own, _ := playlistsModelWith(t, ownTestLibrary(t))
	pressAndLoad(t, own, tabPress(panelview.TabPlaylists))
	assert.False(t, own.openFind(), "gofi's own playlists have no find")
}

// TestSearchTypingIsolation covers the input taking every key that types while it has focus. The
// playback, tab, scope and add keys type into the query. ctrl+r, ctrl+s and the arrows do nothing.
// No controller call is made, which the mock with no expectations checks. Backspace deletes the
// last character, and a paste lands on one line. ctrl+c still quits.
func TestSearchTypingIsolation(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)
	_, gen := m.lineup.Generation()

	send(m, keyRune('/'))

	// The keys that would play, switch tab, change source, add, refresh, open the menu or seek outside
	// the input. The arrows follow, which have no row to move to.
	for _, key := range []tea.KeyPressMsg{
		keyRune('q'), keyCode(tea.KeySpace), keyRune('2'), keyRune('['), keyRune(']'), keyRune('a'),
		keyRune('s'), keyRune('n'), keyRune('m'), keyRune('+'), ctrlKey('r'), ctrlKey('s'),
		keyCode(tea.KeyLeft), keyCode(tea.KeyRight), keyCode(tea.KeyUp), keyCode(tea.KeyDown),
	} {
		send(m, key)
	}

	assert.Contains(t, headerRow(m), "▎/ q 2[]asnm+▏")
	assert.True(t, m.view.search.Showing())
	assert.True(t, m.view.search.Typing(), "down has no row to move to")
	assert.Equal(t, panelview.TabAlbums, m.view.tab)
	assert.False(t, m.view.menuOpen())

	_, after := m.lineup.Generation()
	assert.Equal(t, gen, after, "ctrl+r refreshed nothing")

	send(m, keyCode(tea.KeyBackspace))
	assert.Contains(t, headerRow(m), "▎/ q 2[]asnm▏")

	send(m, tea.PasteMsg{Content: " boards\nof\tcanada"})
	assert.Contains(t, headerRow(m), " boards of canada▏", "the paste lands on one line")

	quit := send(m, ctrlKey('c'))
	require.NotNil(t, quit)
	assert.IsType(t, tea.QuitMsg{}, quit())
}

// TestSearchFocus covers moving between the input and the results. Down, tab and enter move into
// the results once a row shows, keeping the cursor on the first row. Up on the first row, esc and /
// move back. A paste types only while the input has focus.
func TestSearchFocus(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

	searched(t, m, "boards")

	artist, album := library.SearchArtist, library.SearchResults().Albums[0].Title

	// steps lists each key with the focus and the match under the cursor after it.
	steps := []struct {
		// key is the key press.
		key tea.KeyPressMsg
		// focused is the name or title of the match under the cursor after the key.
		focused string
		// typing is whether the input has focus after the key.
		typing bool
	}{
		{keyCode(tea.KeyDown), artist, false},
		{keyCode(tea.KeyDown), album, false},
		{keyRune('k'), artist, false},
		{keyCode(tea.KeyUp), artist, true},
		{keyCode(tea.KeyTab), artist, false},
		{keyCode(tea.KeyEscape), artist, true},
		{keyCode(tea.KeyEnter), artist, false},
		{keyRune('/'), artist, true},
		{keyCode(tea.KeyDown), artist, false},
	}

	for _, step := range steps {
		send(m, step.key)
		assert.Equal(t, step.typing, m.view.search.Typing(), step.key.String())
		assert.Equal(t, step.focused, focusedTitle(m.view.search), step.key.String())
	}

	send(m, tea.PasteMsg{Content: "x"})
	assert.Contains(t, headerRow(m), "▎/ boards▏", "a paste does not type into the results")
	assert.True(t, m.view.search.Showing())
}

// TestSearchScopeKeys covers [ and ] cycling the scope from the results through each source in
// display order and back to every source. The scope shows at the right of the input. A scope starts
// its search at once and asks its one source for 50 matches of each kind, even a source that is out
// of search.
func TestSearchScopeKeys(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))

	// steps lists each key with the scope the input shows after it.
	steps := []struct {
		// scope is the scope the input shows after the key.
		scope string
		// key is the scope key.
		key rune
	}{
		{"Local ▾", ']'},
		{"Jellyfin ▾", ']'},
		{"Local ▾", '['},
		{"all sources ▾", '['},
		{"Plex ▾", '['},
	}

	for _, step := range steps {
		drain(t, m, send(m, keyRune(step.key)))
		assert.Contains(t, headerRow(m), step.scope, string(step.key))
	}

	_, limits := fakes.searchers[plexKey].Asked()
	assert.Equal(t, []int{scopeLimit}, limits, "a scope asks a source that is out of search")

	_, limits = fakes.searchers[jellyfinKey].Asked()
	assert.Equal(t, []int{allLimit, scopeLimit, allLimit}, limits)
}

// TestSearchResultsGlobalKeys covers the results keeping the global keys. Space drives the
// controller. ctrl+r and ctrl+s do nothing. A tab key stops the search and opens its tab.
func TestSearchResultsGlobalKeys(t *testing.T) {
	t.Parallel()

	m, ctrl, fakes := searchModel(t)
	fakes.searchers[source.LocalKey].Reply = library.AnswerWith(0, library.SearchResults(), nil)

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))

	_, gen := m.lineup.Generation()

	ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()

	assert.Nil(t, press(t, m, keyCode(tea.KeySpace)))
	assert.Nil(t, send(m, ctrlKey('r')))
	assert.Nil(t, send(m, ctrlKey('s')))
	assert.False(t, m.view.menuOpen())
	assert.True(t, m.view.search.Showing())

	_, after := m.lineup.Generation()
	assert.Equal(t, gen, after, "ctrl+r refreshed nothing")

	send(m, keyRune('3'))

	assert.False(t, m.view.search.Showing())
	assert.Equal(t, panelview.TabTracks, m.view.tab)
	assert.False(t, m.view.search.Holds())
}

// TestPassesSearch covers the keys that keep their global meaning while the results have focus.
// They are quit and the playback keys, with the shifted arrows seeking. The plain arrows do not
// pass.
func TestPassesSearch(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"q", "space", "n", "m", "shift+left", "shift+right"} {
		assert.True(t, passesSearch(key), key)
	}

	for _, key := range []string{"left", "right", "a", "ctrl+r"} {
		assert.False(t, passesSearch(key), key)
	}

	assert.True(t, isTabKey(panelview.TabQueue.Key()))
	assert.False(t, isTabKey("9"))
}
