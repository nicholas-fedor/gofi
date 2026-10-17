// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/sources/search/mocks"
)

// TestNewSearchStateOrder covers the groups following the design's order, Local first and then
// the servers by name, whatever order the sources come in, with every source getting its slot
// at once: searching when in search and not in search otherwise.
func TestNewSearchStateOrder(t *testing.T) {
	t.Parallel()

	s := newSearchState(t.Context(), idleMembers(t))
	require.NotNil(t, s.setQuery("boards"))

	names := make([]string, 0, len(s.groups))
	for _, group := range s.groups {
		names = append(names, group.source.Name)
	}

	assert.Equal(t, []string{"Local", "Jellyfin", "Navidrome", "Plex"}, names)
	assert.Equal(t, map[string]searchStatus{
		"Local": searchSearching, "Jellyfin": searchSearching, "Navidrome": searchSearching, "Plex": searchOut,
	}, statuses(s))
}

// TestSearchDebounce covers typing: each change of the query starts a 200 ms debounce whose
// tick carries its generation, a tick of an older generation asks nothing, the current tick
// asks each source once with the latest query, and nothing is asked before the debounce ends.
func TestSearchDebounce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		src := &fakeSearcher{reply: answerWith(18*time.Millisecond, sources.Results{}, nil)}
		s := newSearchState(t.Context(), []search.Participant{
			{Searcher: src, Key: "local", Name: "Local", InSearch: true},
		})
		start := time.Now()

		first := s.setQuery("bo")

		time.Sleep(150 * time.Millisecond)

		second := s.setQuery("boa")
		assert.Nil(t, s.setQuery("boa"), "an unchanged query starts nothing")

		stale := tickOf(t, first)
		assert.Equal(t, 200*time.Millisecond, time.Since(start))
		assert.Nil(t, s.tick(stale), "the first query was replaced before its debounce ended")

		fresh := tickOf(t, second)
		assert.Equal(t, 350*time.Millisecond, time.Since(start))

		queries, _ := src.asked()
		assert.Empty(t, queries, "nothing is asked before the debounce ends")

		cmds := s.tick(fresh)
		require.Len(t, cmds, 1)
		assert.Nil(t, s.tick(fresh), "a repeated tick asks nothing more")

		answers := answersOf(t, cmds)
		assert.Equal(t, fresh.gen, answers[0].gen)
		assert.Equal(t, "local", answers[0].key)

		queries, limits := src.asked()
		assert.Equal(t, []string{"boa"}, queries)
		assert.Equal(t, []int{searchLimitAll}, limits)
	})
}

// TestSearchAnswers covers each kind of answer: matches mark the group done with how long the
// source took, a source's error marks it failed, and a source that never answers times out
// after the default timeout. Once every source has answered, the generation's context ends.
func TestSearchAnswers(t *testing.T) {
	t.Parallel()

	// tests lists each source behavior and the group it should give.
	tests := []struct {
		// name names the case.
		name string
		// reply scripts the source.
		reply func(ctx context.Context) (sources.Results, error)
		// err is an error the group's error should wrap, or nil for none.
		err error
		// results are the matches the group should hold.
		results sources.Results
		// status is the group's status.
		status searchStatus
		// took is how long the group should say the source took.
		took time.Duration
	}{
		{
			name:    "matches",
			reply:   answerWith(18*time.Millisecond, boardResults(), nil),
			results: boardResults(),
			status:  searchDone,
			took:    18 * time.Millisecond,
		},
		{
			name:   "server error",
			reply:  answerWith(40*time.Millisecond, sources.Results{}, errHTTP500),
			err:    errHTTP500,
			status: searchFailed,
			took:   40 * time.Millisecond,
		},
		{
			name:   "no answer",
			reply:  hangs,
			err:    search.ErrTimedOut,
			status: searchTimedOut,
			took:   search.DefaultTimeout,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				src := &fakeSearcher{reply: tt.reply}
				s := newSearchState(t.Context(), []search.Participant{
					{Searcher: src, Key: "navidrome:1", Name: "Navidrome", InSearch: true},
				})

				cmds := s.tick(tickOf(t, s.setQuery("boards")))
				require.Len(t, cmds, 1)
				require.NotNil(t, s.cancel, "the generation's requests are in flight")

				answers := answersOf(t, cmds)
				s.answer(&answers[0])

				group := s.groups[0]
				assert.Equal(t, tt.status, group.status)
				assert.Equal(t, tt.took, group.took)
				assert.Equal(t, tt.results, group.results)

				if tt.err == nil {
					require.NoError(t, group.err)
				} else {
					require.ErrorIs(t, group.err, tt.err)
				}

				assert.Nil(t, s.cancel, "the context ends once every source answered")
			})
		})
	}
}

// TestSearchDropsStale covers a new query canceling the requests of the last one and dropping
// their answers when they arrive, a second answer from one source being dropped, and the
// answers of the new query filling the groups.
func TestSearchDropsStale(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		members := boardMembers(
			&fakeSearcher{reply: answerWith(10*time.Millisecond, boardResults(), nil)},
			&fakeSearcher{reply: answerWith(10*time.Millisecond, sources.Results{}, nil)},
			&fakeSearcher{reply: answerWith(10*time.Millisecond, sources.Results{}, nil)},
			mocks.NewMockSearcher(t),
		)
		s := newSearchState(t.Context(), members)

		old := s.tick(tickOf(t, s.setQuery("boa")))
		require.Len(t, old, 3)

		next := s.setQuery("boards")

		for _, msg := range answersOf(t, old) {
			require.ErrorIs(t, msg.answer.Err, context.Canceled, "the new query canceled the old requests")
			s.answer(&msg)
		}

		assert.Equal(t, map[string]searchStatus{
			"Local": searchSearching, "Jellyfin": searchSearching, "Navidrome": searchSearching, "Plex": searchOut,
		}, statuses(s), "answers to the old query are dropped")

		answers := answersOf(t, s.tick(tickOf(t, next)))
		for i := range answers {
			s.answer(&answers[i])
		}

		late := searchAnswerMsg{key: "local", answer: search.Answer{Err: errHTTP500}, gen: s.gen}
		s.answer(&late)

		assert.Equal(t, map[string]searchStatus{
			"Local": searchDone, "Jellyfin": searchDone, "Navidrome": searchDone, "Plex": searchOut,
		}, statuses(s))
		assert.Equal(t, "43 results · 3 of 3 sources", s.counts())
	})
}

// TestSearchNotInSearch covers a source that is out of search: a search of every source shows
// it as not in search and never asks it, which the mock enforces by failing on any call.
func TestSearchNotInSearch(t *testing.T) {
	t.Parallel()

	s := newSearchState(t.Context(), idleMembers(t))

	cmds := s.tick(searchTickMsg{gen: 0})
	assert.Empty(t, cmds, "a tick with no query asks nothing")

	require.NotNil(t, s.setQuery("boards"))

	cmds = s.tick(searchTickMsg{gen: s.gen})
	require.Len(t, cmds, 3)

	for _, msg := range answersOf(t, cmds) {
		assert.NotEqual(t, "plex:3", msg.key)
		s.answer(&msg)
	}

	assert.Equal(t, searchOut, statuses(s)["Plex"])
	assert.Equal(t, "0 results · 3 of 3 sources", s.counts())
}
