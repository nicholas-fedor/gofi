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

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestSearchScope covers searching one source: only its group shows, it is asked at once with
// up to 50 matches of each kind even when it is out of search, a name works as well as a key,
// the scope cycles through every source and back, and a scope change with no query asks nothing.
func TestSearchScope(t *testing.T) {
	t.Parallel()

	plex := &designtest.Searcher{Reply: designtest.AnswerWith(0, sources.Results{}, nil)}
	navidrome := &designtest.Searcher{Reply: designtest.AnswerWith(0, sources.Results{}, nil)}
	nothing := &designtest.Searcher{Reply: designtest.AnswerWith(0, sources.Results{}, nil)}
	s := newState(t, designtest.SearchMembers(nothing, nothing, navidrome, plex))

	assert.Nil(t, s.setScope("navidrome:1"), "no query, no search")
	assert.Empty(t, s.groups)
	assert.Equal(t, "Navidrome", s.scopeName())

	require.NotNil(t, s.setQuery("boards"))

	answers := answersOf(t, s.tick(tickOf(t, s.setScope("Navidrome"))))
	require.Len(t, answers, 1)
	s.answer(&answers[0])
	assert.Equal(t, "navidrome:1", s.scope, "a name is kept as its source's key")

	_, limits := navidrome.Asked()
	assert.Equal(t, []int{limitOne}, limits)
	assert.Equal(t, "0 results · 1 of 1 source", s.counts())

	answers = answersOf(t, s.tick(tickOf(t, s.setScope("plex:3"))))
	require.Len(t, answers, 1)
	assert.Equal(t, "plex:3", answers[0].key, "a source out of search is asked when it is the scope")
	assert.Equal(t, map[string]groupStatus{"Plex": statusSearching}, statuses(s))

	_, limits = plex.Asked()
	assert.Equal(t, []int{limitOne}, limits)

	// The scopes run every source in search, then Local, Jellyfin, Navidrome and Plex.
	require.NotNil(t, s.cycleScope(1))
	assert.Equal(t, allSourcesName, s.scopeName())
	assert.Len(t, s.groups, 4)

	require.NotNil(t, s.cycleScope(1))
	assert.Equal(t, "Local", s.scopeName())

	require.NotNil(t, s.cycleScope(-2))
	assert.Equal(t, "Plex", s.scopeName())

	require.NotNil(t, s.setScope("Navidrome"))
	require.NotNil(t, s.cycleScope(1))
	assert.Equal(t, "Plex", s.scopeName(), "a scope set by name cycles on from its source")

	assert.Nil(t, s.setScope("missing"), "a scope that matches no source asks nothing")
	assert.Equal(t, "missing", s.scopeName())
	assert.Empty(t, s.groups)
	assert.Empty(t, s.tick(tickMsg{gen: s.gen}))
}

// TestSearchStop covers leaving the search: the requests in flight end at once rather than at
// their timeout, their answers are dropped, and the query is cleared.
func TestSearchStop(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		s := newState(t, []search.Participant{
			{Searcher: &designtest.Searcher{Reply: designtest.Hangs}, Key: "navidrome:1", Name: "Navidrome", InSearch: true},
		})
		start := time.Now()

		cmds := s.tick(tickOf(t, s.setQuery("boards")))
		require.Len(t, cmds, 1)

		done := make(chan tea.Msg, 1)

		go func() { done <- cmds[0]() }()

		synctest.Wait()
		s.stop()

		msg, ok := (<-done).(answerMsg)
		require.True(t, ok)
		require.ErrorIs(t, msg.answer.Err, context.Canceled)
		assert.Equal(t, debounce, time.Since(start), "the request ended without waiting for its timeout")

		s.answer(&msg)
		assert.Empty(t, s.query)
		assert.Empty(t, s.groups)
		assert.Empty(t, s.counts())
	})
}

// TestSearchTyping covers adding text to the query and deleting from its end, by whole
// characters, with a query that becomes blank clearing the results and asking nothing.
func TestSearchTyping(t *testing.T) {
	t.Parallel()

	s := newState(t, designtest.IdleSearchMembers(t))

	require.NotNil(t, s.insert("夜"))
	require.NotNil(t, s.insert("に"))
	assert.Equal(t, "夜に", s.query)
	require.NotNil(t, s.backspace())
	assert.Equal(t, "夜", s.query)
	assert.Len(t, s.groups, 4)

	assert.Nil(t, s.backspace(), "a blank query asks nothing")
	assert.Empty(t, s.query)
	assert.Empty(t, s.groups)
	assert.Nil(t, s.backspace(), "deleting from an empty query changes nothing")
	assert.Nil(t, s.insert("  "), "spaces alone ask nothing")
}
