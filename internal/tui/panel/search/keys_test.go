// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/search/results"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestKeyTyping covers the keys while the input has focus. Every key that types edits the query,
// and space types a space. Backspace deletes the last character, and down has no row to move to.
// Esc closes the view and tells the caller.
func TestKeyTyping(t *testing.T) {
	t.Parallel()

	s := newState(t, library.IdleSearchMembers(t))
	openAt(s, 15)

	for _, key := range []struct{ name, text string }{
		{"q", "q"}, {keymap.Space, ""}, {"2", "2"}, {"[", "["}, {"a", "a"}, {"ctrl+r", ""}, {keymap.Left, ""},
	} {
		_, ok := s.Key(key.name, key.text)
		assert.True(t, ok, "the input takes %s", key.name)
	}

	assert.Equal(t, "q 2[a", s.query)

	_, ok := s.Key(keymap.Backspace, "")
	require.True(t, ok)
	assert.Equal(t, "q 2[", s.query)

	_, ok = s.Key(keymap.Down, "")
	require.True(t, ok)
	assert.True(t, s.Typing(), "down has no row to move to")

	closed, ok := s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.Nil(t, closed)
	assert.False(t, s.Showing())
	assert.Empty(t, s.query, "esc ends the search")
}

// TestKeyResults covers the keys while the results have focus. The movement keys and tab move the
// cursor. Up on the first row and esc give the focus back to the input. The scope keys change the
// scope, and the keys the results leave go back to the caller.
func TestKeyResults(t *testing.T) {
	t.Parallel()

	s := boardState(t, 15)
	resumeAt(s, 15)

	_, ok := s.Key(keymap.Down, "")
	require.True(t, ok)
	assert.Equal(t, results.KindAlbum, selected(s).Kind)

	_, ok = s.Key("k", "")
	require.True(t, ok)
	assert.Equal(t, results.KindArtist, selected(s).Kind)

	_, ok = s.Key(keymap.Up, "")
	require.True(t, ok)
	assert.True(t, s.Typing(), "up on the first row goes back to the input")

	resumeAt(s, 15)
	_, ok = s.Key(keymap.NextFocus, "")
	require.True(t, ok)
	assert.Equal(t, results.KindArtist, selected(s).Kind, "tab finds no other group with rows")

	_, ok = s.Key(keymap.Search, "")
	require.True(t, ok)
	assert.True(t, s.Typing(), "the search key goes back to the input")

	resumeAt(s, 15)

	cmd, ok := s.Key("]", "")
	require.True(t, ok)
	assert.NotNil(t, cmd, "a scope starts its search at once")
	assert.Equal(t, "local", s.list.Scope())

	for _, key := range []string{keymap.Favorite, keymap.AddTo, "q", "3"} {
		_, ok = s.Key(key, "")
		assert.False(t, ok, "the results leave %s", key)
	}
}

// TestKeyActs covers enter and a on the results, which act on the result under the cursor.
func TestKeyActs(t *testing.T) {
	t.Parallel()

	s := navidromeState(t, nil)
	resumeAt(s, 30)

	enter, ok := s.Key(keymap.Enter, "")
	require.True(t, ok)
	assert.IsType(t, view.OpenArtistMsg{}, run(t, enter))

	add, ok := s.Key("a", "a")
	require.True(t, ok)
	assert.Nil(t, add, "an artist adds nothing")
}

// TestPaste covers a paste typing into the query on one line while the input has focus, and
// going back to the caller while the results have it or the view does not show.
func TestPaste(t *testing.T) {
	t.Parallel()

	s := newState(t, library.IdleSearchMembers(t))

	_, ok := s.Paste("boards")
	assert.False(t, ok, "a closed view takes no paste")

	openAt(s, 15)

	cmd, ok := s.Paste("boards\nof\tcanada")
	require.True(t, ok)
	assert.NotNil(t, cmd, "the paste starts the debounce")
	assert.Equal(t, "boards of canada", s.query)

	resumeAt(s, 15)

	_, ok = s.Paste("x")
	assert.False(t, ok, "the results take no paste")
}

// TestSearchScope covers searching one source. Only its group shows. It is asked at once with up
// to 50 matches of each kind, even when it is out of search. A name works as well as a key. The
// scope cycles through every source and back, and a scope change with no query asks nothing.
func TestSearchScope(t *testing.T) {
	t.Parallel()

	plex := &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
	navidrome := &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
	nothing := &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
	s := newState(t, library.SearchMembers(nothing, nothing, navidrome, plex))

	assert.Nil(t, s.setScope("subsonic:1"), "no query, no search")
	assert.Empty(t, s.list.Groups())
	assert.Equal(t, "Navidrome", s.scopeName())

	require.NotNil(t, s.setQuery("boards"))

	answers := answersOf(t, s.tick(tickOf(t, s.setScope("Navidrome"))))
	require.Len(t, answers, 1)
	s.answer(&answers[0])
	assert.Equal(t, "subsonic:1", s.list.Scope(), "a name is kept as its source's key")

	_, limits := navidrome.Asked()
	assert.Equal(t, []int{search.LimitOne}, limits)
	assert.Equal(t, "0 results · 1 of 1 source", s.list.Counts())

	answers = answersOf(t, s.tick(tickOf(t, s.setScope("plex:3"))))
	require.Len(t, answers, 1)
	assert.Equal(t, "plex:3", answers[0].key, "a source out of search is asked when it is the scope")
	assert.Equal(t, map[string]results.Status{"Plex": results.Searching}, statuses(s))

	_, limits = plex.Asked()
	assert.Equal(t, []int{search.LimitOne}, limits)

	// The scopes run every source in search, then Local, Jellyfin, Navidrome and Plex.
	require.NotNil(t, s.cycleScope(1))
	assert.Equal(t, allSourcesName, s.scopeName())
	assert.Len(t, s.list.Groups(), 4)

	require.NotNil(t, s.cycleScope(1))
	assert.Equal(t, "Local", s.scopeName())

	require.NotNil(t, s.cycleScope(-2))
	assert.Equal(t, "Plex", s.scopeName())

	require.NotNil(t, s.setScope("Navidrome"))
	require.NotNil(t, s.cycleScope(1))
	assert.Equal(t, "Plex", s.scopeName(), "a scope set by name cycles on from its source")

	assert.Nil(t, s.setScope("missing"), "a scope that matches no source asks nothing")
	assert.Equal(t, "missing", s.scopeName())
	assert.Empty(t, s.list.Groups())
	assert.Empty(t, s.tick(tickMsg{gen: s.gen}))
}

// TestSearchStop covers leaving the search. The requests in flight end at once rather than at
// their timeout. Their answers are dropped, and the query is cleared.
func TestSearchStop(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		s := newState(t, []search.Participant{
			{Searcher: &library.Searcher{Reply: library.Hangs}, Key: "subsonic:1", Name: "Navidrome", InSearch: true},
		})
		start := time.Now()

		cmds := s.tick(tickOf(t, s.setQuery("boards")))
		require.Len(t, cmds, 1)

		done := make(chan tea.Msg, 1)

		go func() { done <- cmds[0]() }()

		synctest.Wait()
		s.stop(s.list.Scope())

		msg, ok := (<-done).(answerMsg)
		require.True(t, ok)
		require.ErrorIs(t, msg.answer.Err, context.Canceled)
		assert.Equal(t, debounce, time.Since(start), "the request ended without waiting for its timeout")

		s.answer(&msg)
		assert.Empty(t, s.query)
		assert.Empty(t, s.list.Groups())
		assert.Empty(t, s.list.Counts())
	})
}

// TestSearchTyping covers adding text to the query and deleting from its end, by whole
// characters. A query that becomes blank clears the results and asks nothing.
func TestSearchTyping(t *testing.T) {
	t.Parallel()

	s := newState(t, library.IdleSearchMembers(t))

	require.NotNil(t, s.insert("夜"))
	require.NotNil(t, s.insert("に"))
	assert.Equal(t, "夜に", s.query)
	require.NotNil(t, s.backspace())
	assert.Equal(t, "夜", s.query)
	assert.Len(t, s.list.Groups(), 4)

	assert.Nil(t, s.backspace(), "a blank query asks nothing")
	assert.Empty(t, s.query)
	assert.Empty(t, s.list.Groups())
	assert.Nil(t, s.backspace(), "deleting from an empty query changes nothing")
	assert.Nil(t, s.insert("  "), "spaces alone ask nothing")
}
