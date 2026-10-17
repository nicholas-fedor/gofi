// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestSearchOpenAndClose covers / opening the Search view over the open tab with the input in
// focus and no tab highlighted, and esc closing it back to that tab and stopping the search, so
// the view opens empty the next time.
func TestSearchOpenAndClose(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)
	selected := designtest.SGR(designtest.Palette(t).CursorBold)

	send(m, keyRune('3'))
	require.Contains(t, strings.Split(m.View().Content, "\n")[1], selected, "the Tracks tab is highlighted")

	send(m, keyRune('/'))

	require.True(t, m.view.searching)
	assert.True(t, m.view.typing)
	assert.Equal(t, tabTracks, m.view.tab, "the tab stays for esc to go back to")
	assert.NotContains(t, strings.Split(m.View().Content, "\n")[1], selected, "no tab is highlighted")
	assert.Contains(t, headerRow(m), "gofi › Search     ▎/ ▏")
	assert.Contains(t, headerRow(m), "all sources ▾")

	typed(m, "boards")
	require.True(t, m.view.search.holds())
	assert.Contains(t, headerRow(m), "▎/ boards▏")

	send(m, keyCode(tea.KeyEscape))

	assert.False(t, m.view.searching)
	assert.Equal(t, tabTracks, m.view.tab)
	assert.Empty(t, m.view.search.query, "esc stops the search")
	assert.False(t, m.view.search.holds())
	assert.Contains(t, headerRow(m), "gofi › Tracks")
}

// TestSearchCompactOnly covers the Search view living in the compact layout only: / does
// nothing in the mini layout, and a resize out of the compact layout stops the search.
func TestSearchCompactOnly(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)

	send(m, tea.WindowSizeMsg{Width: 37, Height: 12})
	send(m, keyRune('/'))
	assert.False(t, m.view.searching)

	send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	send(m, keyRune('/'))
	typed(m, "boards")
	send(m, tea.WindowSizeMsg{Width: 37, Height: 12})

	assert.False(t, m.view.searching)
	assert.False(t, m.view.search.holds(), "leaving the compact layout stops the search")
}

// TestSearchTypingIsolation covers the input taking every key that types while it has focus:
// the playback, tab, scope and add keys type into the query, ctrl+r, ctrl+s and the arrows do
// nothing, and no controller call is made, which the mock with no expectations checks.
// Backspace deletes the last character, a paste lands on one line, and ctrl+c still quits.
func TestSearchTypingIsolation(t *testing.T) {
	t.Parallel()

	m, _, _ := searchModel(t)
	_, gen := m.lineup.generation()

	send(m, keyRune('/'))

	// The keys that would play, switch tab, change source, add, refresh, open the menu or seek
	// outside the input, and the arrows, which have no row to move to.
	for _, key := range []tea.KeyPressMsg{
		keyRune('q'), keyCode(tea.KeySpace), keyRune('2'), keyRune('['), keyRune(']'), keyRune('a'),
		keyRune('s'), keyRune('n'), keyRune('m'), keyRune('+'), ctrlKey('r'), ctrlKey('s'),
		keyCode(tea.KeyLeft), keyCode(tea.KeyRight), keyCode(tea.KeyUp), keyCode(tea.KeyDown),
	} {
		send(m, key)
	}

	assert.Equal(t, "q 2[]asnm+", m.view.search.query)
	assert.True(t, m.view.searching)
	assert.True(t, m.view.typing, "down has no row to move to")
	assert.Equal(t, tabAlbums, m.view.tab)
	assert.False(t, m.view.menu.open)

	_, after := m.lineup.generation()
	assert.Equal(t, gen, after, "ctrl+r refreshed nothing")

	send(m, keyCode(tea.KeyBackspace))
	assert.Equal(t, "q 2[]asnm", m.view.search.query)

	send(m, tea.PasteMsg{Content: " boards\nof\tcanada"})
	assert.Equal(t, "q 2[]asnm boards of canada", m.view.search.query)

	quit := send(m, ctrlKey('c'))
	require.NotNil(t, quit)
	assert.IsType(t, tea.QuitMsg{}, quit())
}

// TestModelSearchDebounce covers typing through to results: each key restarts the debounce, a
// replaced query asks nothing, and the last query is asked of each source in search once, for
// 10 matches of each kind. The source out of search is never asked. The answers stream into
// their groups and set each source's status.
func TestModelSearchDebounce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		m, _, fakes := searchModel(t)
		fakes.searchers[sources.LocalKey].reply = answerWith(18*time.Millisecond, boardResults(), nil)
		fakes.searchers[jellyfinKey].reply = answerWith(30*time.Millisecond, sources.Results{}, errHTTP500)
		fakes.searchers[navidromeKey].reply = answerWith(41*time.Millisecond, navidromeResults(), nil)

		send(m, keyRune('/'))

		replaced := typed(m, "bo")

		time.Sleep(100 * time.Millisecond)

		last := typed(m, "ards")

		drain(t, m, replaced)

		for key, searcher := range fakes.searchers {
			queries, _ := searcher.asked()
			assert.Empty(t, queries, "%s is asked nothing before the debounce of the last key ends", key)
		}

		drain(t, m, last)

		// Each source in search is asked once, with the last query.
		for _, key := range []string{sources.LocalKey, jellyfinKey, navidromeKey} {
			queries, limits := fakes.searchers[key].asked()
			assert.Equal(t, []string{"boards"}, queries, key)
			assert.Equal(t, []int{searchLimitAll}, limits, key)
		}

		queries, _ := fakes.searchers[plexKey].asked()
		assert.Empty(t, queries, "Plex is not in search")

		assert.Equal(t, StatusConnected, statusOfSource(t, m, sources.LocalKey))
		assert.Equal(t, StatusOffline, statusOfSource(t, m, jellyfinKey))
		assert.Equal(t, StatusConnected, statusOfSource(t, m, navidromeKey))
		assert.Equal(t, StatusUnchecked, statusOfSource(t, m, plexKey))

		frame := plainFrame(m)
		assert.Contains(t, frame, "Search 47 results · 3 of 3 sources")
		assert.Contains(t, frame, "error: HTTP 500")
		assert.Contains(t, frame, "not in search")
	})
}

// TestSearchStatusReports covers an answer to the current query setting its source's status
// as a page of albums does: matches mark it connected, refused credentials ask to sign in, and
// a failure marks it offline. A search that timed out, a canceled search and an answer to an
// older query say nothing about the source, so a connected source stays connected and an
// offline one offline, and the older answer does not land.
func TestSearchStatusReports(t *testing.T) {
	t.Parallel()

	timedOut := fmt.Errorf("%w after 5s", search.ErrTimedOut)

	// tests lists each answer with the status Navidrome should end up with.
	tests := []struct {
		// err is the answer's error.
		err error
		// name names the case.
		name string
		// before lists the outcomes of calls made for Navidrome before the search, such as a page
		// of albums that loaded or failed, which set its status first.
		before []error
		// want is the status Navidrome should end with.
		want Status
		// stale is whether a newer query replaces the one the answer is for.
		stale bool
	}{
		{name: "matches", want: StatusConnected},
		{name: "failed", err: errHTTP500, want: StatusOffline},
		{name: "failed while connected", err: errHTTP500, before: []error{nil}, want: StatusOffline},
		{name: "refused credentials", err: fmt.Errorf("search3: %w", sources.ErrSignIn), want: StatusSignIn},
		{name: "timed out", err: timedOut, want: StatusUnchecked},
		{name: "timed out while connected", err: timedOut, before: []error{nil}, want: StatusConnected},
		{name: "timed out while offline", err: timedOut, before: []error{errHTTP500}, want: StatusOffline},
		{name: "canceled", err: fmt.Errorf("search: %w", context.Canceled), want: StatusUnchecked},
		{name: "older query", err: errHTTP500, want: StatusUnchecked, stale: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _, _ := searchModel(t)

			for _, err := range tt.before {
				_, gen := m.lineup.generation()
				m.lineup.report(gen, navidromeKey, err)
			}

			send(m, keyRune('/'))
			typed(m, "boards")

			gen := m.view.search.gen
			require.NotNil(t, send(m, searchTickMsg{gen: gen}), "the tick starts the search")

			if tt.stale {
				typed(m, "!")
			}

			send(m, searchAnswerMsg{key: navidromeKey, answer: search.Answer{Err: tt.err}, gen: gen})

			assert.Equal(t, tt.want, statusOfSource(t, m, navidromeKey))

			if tt.stale {
				assert.Equal(t, searchSearching, statuses(m.view.search)["Navidrome"], "the older answer does not land")
			}
		})
	}
}

// TestSearchFocus covers moving between the input and the results: down, tab and enter move
// into the results once a row shows, keeping the cursor on the first row, and up on the first
// row, esc and / move back. A paste types only while the input has focus.
func TestSearchFocus(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[sources.LocalKey].reply = answerWith(0, boardResults(), nil)

	searched(t, m, "boards")

	// steps lists each key with the focus and the kind of row under the cursor after it.
	steps := []struct {
		// key is the key press.
		key tea.KeyPressMsg
		// kind is the kind of row under the cursor after the key.
		kind resultKind
		// typing is whether the input has focus after the key.
		typing bool
	}{
		{keyCode(tea.KeyDown), kindArtist, false},
		{keyCode(tea.KeyDown), kindAlbum, false},
		{keyRune('k'), kindArtist, false},
		{keyCode(tea.KeyUp), kindArtist, true},
		{keyCode(tea.KeyTab), kindArtist, false},
		{keyCode(tea.KeyEscape), kindArtist, true},
		{keyCode(tea.KeyEnter), kindArtist, false},
		{keyRune('/'), kindArtist, true},
		{keyCode(tea.KeyDown), kindArtist, false},
	}

	for _, step := range steps {
		send(m, step.key)
		assert.Equal(t, step.typing, m.view.typing, step.key.String())

		line, ok := m.view.search.selected()
		require.True(t, ok)
		assert.Equal(t, step.kind, line.kind, step.key.String())
	}

	send(m, tea.PasteMsg{Content: "x"})
	assert.Equal(t, "boards", m.view.search.query, "a paste does not type into the results")
	assert.True(t, m.view.searching)
}

// TestSearchScopeKeys covers [ and ] cycling the scope from the results, through each source in
// display order and back to every source, with the scope at the right of the input. A scope
// starts its search at once and asks its one source for 50 matches of each kind, even a source
// that is out of search.
func TestSearchScopeKeys(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[sources.LocalKey].reply = answerWith(0, boardResults(), nil)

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

	_, limits := fakes.searchers[plexKey].asked()
	assert.Equal(t, []int{searchLimitOne}, limits, "a scope asks a source that is out of search")

	_, limits = fakes.searchers[jellyfinKey].asked()
	assert.Equal(t, []int{searchLimitAll, searchLimitOne, searchLimitAll}, limits)
}

// TestSearchResultsGlobalKeys covers the results keeping the global keys: space drives the
// controller, ctrl+r and ctrl+s do nothing, and a tab key stops the search and opens its tab.
func TestSearchResultsGlobalKeys(t *testing.T) {
	t.Parallel()

	m, ctrl, fakes := searchModel(t)
	fakes.searchers[sources.LocalKey].reply = answerWith(0, boardResults(), nil)

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))

	_, gen := m.lineup.generation()

	ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()

	assert.Nil(t, press(t, m, keyCode(tea.KeySpace)))
	assert.Nil(t, send(m, ctrlKey('r')))
	assert.Nil(t, send(m, ctrlKey('s')))
	assert.False(t, m.view.menu.open)
	assert.True(t, m.view.searching)

	_, after := m.lineup.generation()
	assert.Equal(t, gen, after, "ctrl+r refreshed nothing")

	send(m, keyRune('3'))

	assert.False(t, m.view.searching)
	assert.Equal(t, tabTracks, m.view.tab)
	assert.False(t, m.view.search.holds())
}
