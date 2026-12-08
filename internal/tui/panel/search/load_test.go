// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// TestUpdate covers the messages the view handles. A tick starts the requests of its generation,
// and an answer is added to its group. Any other message is left to the caller.
func TestUpdate(t *testing.T) {
	t.Parallel()

	s := newState(t, library.IdleSearchMembers(t))
	require.NotNil(t, s.setQuery("boards"))

	cmd, ok := s.Update(tickMsg{gen: s.gen})
	require.True(t, ok)
	require.NotNil(t, cmd)

	batch, isBatch := cmd().(tea.BatchMsg)
	require.True(t, isBatch)
	require.Len(t, batch, 3)

	answer, isAnswer := batch[0]().(answerMsg)
	require.True(t, isAnswer)

	cmd, ok = s.Update(answer)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, "done", statuses(t, s)["Local"])

	_, ok = s.Update(tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestUpdatePlayNext covers Play next, which has the track under the cursor play right after
// what plays. On an artist it does nothing.
func TestUpdatePlayNext(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	s := navidromeState(t, ctrl)
	found := library.NavidromeSearchResults()

	cmd, ok := s.Update(view.PlayNextMsg{})
	assert.True(t, ok)
	assert.Nil(t, cmd, "an artist plays nothing next")

	s.list.Select(rowOf(t, s, library.SearchNavidromeKey, "TRACKS", 1))
	ctrl.EXPECT().PlayNext(mock.Anything, []queue.Item{queue.ItemOf(found.Tracks[1])}).Return(nil).Once()

	cmd, ok = s.Update(view.PlayNextMsg{})
	require.True(t, ok)
	assert.Nil(t, run(t, cmd))
}

// TestSearchStatusReports covers an answer to the current query reporting to the lineup, so it
// sets its source's status as a page of albums does. Matches, refused credentials and a failure
// report. A search that timed out, a canceled search and an answer to an older query report
// nothing. The older answer does not land.
func TestSearchStatusReports(t *testing.T) {
	t.Parallel()

	timedOut := library.TimedOut(t.Context()).Err

	// tests lists each answer with whether it reports.
	tests := []struct {
		// err is the answer's error.
		err error
		// name names the case.
		name string
		// reports is whether the answer reports to the lineup.
		reports bool
		// stale is whether a newer query replaces the one the answer is for.
		stale bool
	}{
		{name: "matches", reports: true},
		{name: "failed", err: library.ErrHTTP500, reports: true},
		{name: "refused credentials", err: fmt.Errorf("search3: %w", source.ErrSignIn), reports: true},
		{name: "timed out", err: timedOut},
		{name: "canceled", err: fmt.Errorf("search: %w", context.Canceled)},
		{name: "older query", err: library.ErrHTTP500, stale: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newState(t, library.IdleSearchMembers(t))
			lineup, ok := s.deps.Lineup.(*fakeLineup)
			require.True(t, ok)

			require.NotNil(t, s.setQuery("boards"))

			gen := s.gen
			require.NotEmpty(t, s.tick(tickMsg{gen: gen}), "the tick starts the search")

			if tt.stale {
				s.setQuery("boards!")
			}

			s.Update(answerMsg{key: library.SearchNavidromeKey, answer: search.Answer{Err: tt.err}, gen: gen})

			err, reported := lineup.reports[library.SearchNavidromeKey]
			assert.Equal(t, tt.reports, reported)

			if reported {
				assert.Equal(t, tt.err, err)
			}

			if tt.stale {
				assert.Equal(t, "searching", statuses(t, s)["Navidrome"], "the older answer does not land")
			}
		})
	}
}

// TestUpdatePaste covers pasted text, which the input takes while it has the focus and the view
// leaves otherwise.
func TestUpdatePaste(t *testing.T) {
	t.Parallel()

	s := newState(t, nil)

	_, ok := s.Update(tea.PasteMsg{Content: "boards"})
	assert.False(t, ok, "a closed view takes no paste")

	openAt(s, 10)

	_, ok = s.Update(tea.PasteMsg{Content: "boards"})
	assert.True(t, ok)
	assert.Equal(t, "boards", s.query)
}

// TestRestartOrder covers the groups following the design's order, Local first and then the
// servers by name, whatever order the sources come in. Every source gets its slot at once:
// searching when in search and not in search otherwise.
func TestRestartOrder(t *testing.T) {
	t.Parallel()

	s := newState(t, library.IdleSearchMembers(t))
	require.NotNil(t, s.setQuery("boards"))

	names := make([]string, 0, len(s.list.Groups()))
	for _, group := range s.list.Groups() {
		names = append(names, group.Source.Name)
	}

	assert.Equal(t, []string{"Local", "Jellyfin", "Navidrome", "Plex"}, names)
	assert.Equal(t, map[string]string{
		"Local": "searching", "Jellyfin": "searching", "Navidrome": "searching", "Plex": "out",
	}, statuses(t, s))
}

// TestSearchDebounce covers typing. Each change of the query starts a 200 ms debounce whose tick
// has its generation. A tick of an older generation starts no request. The current tick sends the
// latest query to each source once. The sources receive no query before the debounce ends.
func TestSearchDebounce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		src := &library.Searcher{Reply: library.AnswerWith(18*time.Millisecond, catalog.Results{}, nil)}
		s := newState(t, []search.Participant{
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

		queries, _ := src.Asked()
		assert.Empty(t, queries, "nothing is asked before the debounce ends")

		cmds := s.tick(fresh)
		require.Len(t, cmds, 1)
		assert.Nil(t, s.tick(fresh), "a repeated tick asks nothing more")

		answers := answersOf(t, cmds)
		assert.Equal(t, fresh.gen, answers[0].gen)
		assert.Equal(t, "local", answers[0].key)

		queries, limits := src.Asked()
		assert.Equal(t, []string{"boa"}, queries)
		assert.Equal(t, []int{search.Limit("")}, limits)
	})
}

// TestSearchAnswers covers each kind of answer. Matches mark the group done with how long the
// source took. A source's error marks it failed. A source that never answers times out after the
// default timeout. Once every source has answered, the generation's context ends.
func TestSearchAnswers(t *testing.T) {
	t.Parallel()

	// tests lists each source behavior and the group it should give.
	tests := []struct {
		// name names the case.
		name string
		// reply scripts the source.
		reply func(ctx context.Context) (catalog.Results, error)
		// err is an error the group's error should wrap, or nil for none.
		err error
		// results are the matches the group should have.
		results catalog.Results
		// status is the group's status.
		status string
		// took is how long the group should say the source took.
		took time.Duration
		// timedOut is whether the group's error should be a timed-out search's.
		timedOut bool
	}{
		{
			name:    "matches",
			reply:   library.AnswerWith(18*time.Millisecond, library.SearchResults(), nil),
			results: library.SearchResults(),
			status:  "done",
			took:    18 * time.Millisecond,
		},
		{
			name:   "server error",
			reply:  library.AnswerWith(40*time.Millisecond, catalog.Results{}, library.ErrHTTP500),
			err:    library.ErrHTTP500,
			status: "failed",
			took:   40 * time.Millisecond,
		},
		{
			name:     "no answer",
			reply:    library.Hangs,
			status:   "timed out",
			timedOut: true,
			took:     search.DefaultTimeout,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				src := &library.Searcher{Reply: tt.reply}
				s := newState(t, []search.Participant{
					{Searcher: src, Key: "subsonic:1", Name: "Navidrome", InSearch: true},
				})

				cmds := s.tick(tickOf(t, s.setQuery("boards")))
				require.Len(t, cmds, 1)
				require.NotNil(t, s.cancel, "the generation's requests are in flight")

				answers := answersOf(t, cmds)
				s.answer(&answers[0])

				group := s.list.Groups()[0]
				assert.Equal(t, tt.status, statuses(t, s)["Navidrome"])
				assert.Equal(t, tt.took, group.Took)
				assert.Equal(t, tt.results, group.Results)

				switch {
				case tt.timedOut:
					assert.Equal(t, search.StatusTimedOut, (&search.Answer{Err: group.Err}).Status())
				case tt.err == nil:
					require.NoError(t, group.Err)
				default:
					require.ErrorIs(t, group.Err, tt.err)
				}

				assert.Nil(t, s.cancel, "the context ends once every source answered")
			})
		})
	}
}

// TestSearchDropsStale covers a new query canceling the requests of the last one and dropping
// their answers when they arrive. A second answer from one source is dropped. The answers of the
// new query fill the groups.
func TestSearchDropsStale(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		members := library.SearchMembers(
			&library.Searcher{Reply: library.AnswerWith(10*time.Millisecond, library.SearchResults(), nil)},
			&library.Searcher{Reply: library.AnswerWith(10*time.Millisecond, catalog.Results{}, nil)},
			&library.Searcher{Reply: library.AnswerWith(10*time.Millisecond, catalog.Results{}, nil)},
			mocks.NewMockSearcher(t),
		)
		s := newState(t, members)

		old := s.tick(tickOf(t, s.setQuery("boa")))
		require.Len(t, old, 3)

		next := s.setQuery("boards")

		for _, msg := range answersOf(t, old) {
			require.ErrorIs(t, msg.answer.Err, context.Canceled, "the new query canceled the old requests")
			s.answer(&msg)
		}

		assert.Equal(t, map[string]string{
			"Local": "searching", "Jellyfin": "searching", "Navidrome": "searching", "Plex": "out",
		}, statuses(t, s), "answers to the old query are dropped")

		answers := answersOf(t, s.tick(tickOf(t, next)))
		for i := range answers {
			s.answer(&answers[i])
		}

		late := answerMsg{key: "local", answer: search.Answer{Err: library.ErrHTTP500}, gen: s.gen}
		s.answer(&late)

		assert.Equal(t, map[string]string{
			"Local": "done", "Jellyfin": "done", "Navidrome": "done", "Plex": "out",
		}, statuses(t, s))
		assert.Equal(t, "43 results · 3 of 3 sources", s.list.Counts())
	})
}

// TestSearchNotInSearch covers a source that is out of search. A search of every source shows it
// as not in search and never asks it. The mock enforces that by failing on any call.
func TestSearchNotInSearch(t *testing.T) {
	t.Parallel()

	s := newState(t, library.IdleSearchMembers(t))

	cmds := s.tick(tickMsg{gen: 0})
	assert.Empty(t, cmds, "a tick with no query asks nothing")

	require.NotNil(t, s.setQuery("boards"))

	cmds = s.tick(tickMsg{gen: s.gen})
	require.Len(t, cmds, 3)

	for _, msg := range answersOf(t, cmds) {
		assert.NotEqual(t, "plex:3", msg.key)
		s.answer(&msg)
	}

	assert.Equal(t, "out", statuses(t, s)["Plex"])
	assert.Equal(t, "0 results · 3 of 3 sources", s.list.Counts())
}

// TestAskWithoutAsker covers a view with no asker, which asks each source's searcher itself
// within the default timeout.
func TestAskWithoutAsker(t *testing.T) {
	t.Parallel()

	src := &library.Searcher{Reply: library.AnswerWith(0, library.NavidromeSearchResults(), nil)}
	target := search.Participant{Searcher: src, Key: library.SearchNavidromeKey, Name: "Navidrome", InSearch: true}

	msg, ok := askSource(t.Context(), nil, target, "boards", catalog.KindAll, search.Limit(""), 3)().(answerMsg)
	require.True(t, ok)
	require.NoError(t, msg.answer.Err)
	assert.Equal(t, library.NavidromeSearchResults(), msg.answer.Results)
	assert.Equal(t, uint64(3), msg.gen)

	queries, limits := src.Asked()
	assert.Equal(t, []string{"boards"}, queries)
	assert.Equal(t, []int{search.Limit("")}, limits)
}

// TestFindOverFind covers a find started while another holds its results, as one an artist was
// opened from does. The new find keeps the scope from before the first. Ending a search that is
// no find keeps its scope.
func TestFindOverFind(t *testing.T) {
	t.Parallel()

	s := newState(t, library.IdleSearchMembers(t))
	s.setScope(library.SearchNavidromeKey)

	s.Find(source.LocalKey, catalog.KindAlbums)
	s.Find(source.LocalKey, catalog.KindTracks)
	assert.Equal(t, "Local", s.scopeName())
	assert.Equal(t, "tracks", s.kindName())

	s.stop(s.endFind())
	assert.Equal(t, library.SearchNavidromeKey, s.list.Scope())
	assert.Equal(t, catalog.KindAll, s.kind)

	s.stop(s.endFind())
	assert.Equal(t, library.SearchNavidromeKey, s.list.Scope(), "a search that is no find stays")
}
