// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// fakeLineup is a source set that holds a fixed list of search participants and records the
// outcomes the searches report, by source key.
type fakeLineup struct {
	// ctx is the context of the current generation.
	ctx context.Context //nolint:containedctx // The fake hands out the test's context.
	// reports holds the reported outcomes, by source key.
	reports map[string]error
	// members are the participants.
	members []search.Participant
	// gen is the current generation.
	gen uint64
}

// The fake source set serves the view.
var _ Lineup = (*fakeLineup)(nil)

// Generation returns the current generation.
//
// Returns:
//   - context.Context: the generation's context.
//   - uint64: the generation.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Participants returns the fixed participants.
//
// Returns:
//   - []search.Participant: the participants.
func (l *fakeLineup) Participants() []search.Participant {
	return l.members
}

// Report records the outcome of a search made in the current generation.
//
// Parameters:
//   - gen: the generation the search was made in.
//   - key: the source's key.
//   - err: the search's failure, or nil.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	if gen == l.gen {
		l.reports[key] = err
	}
}

// newState returns a closed Search view over fixed sources, which asks them itself.
func newState(t *testing.T, members []search.Participant) *State {
	t.Helper()

	return newStateWith(t, members, Deps{})
}

// newStateWith returns a closed Search view over fixed sources, with the controller, the check
// of the tracks that do not play in full and the controller calls deps gives. The view asks the
// sources itself and logs nowhere.
func newStateWith(t *testing.T, members []search.Participant, deps Deps) *State {
	t.Helper()

	nop := zerolog.Nop()
	deps.Lineup = &fakeLineup{ctx: t.Context(), reports: map[string]error{}, members: members, gen: 1}
	deps.Asker = designtest.SearchAsker{}
	deps.Log = &nop

	return New(t.Context(), deps)
}

// boardState returns the search the 80x24 board shows for "boards": Local answered in 18 ms,
// Jellyfin failed with HTTP 500, Navidrome is still searching and Plex is out of search. The
// panel is rows lines tall inside, or has no limit for 0.
func boardState(t *testing.T, rows int) *State {
	t.Helper()

	s := newState(t, designtest.IdleSearchMembers(t))
	s.Resize(rows)
	require.NotNil(t, s.setQuery("boards"))
	require.Len(t, s.tick(tickMsg{gen: s.gen}), 3)

	for _, msg := range []answerMsg{
		{key: "local", answer: search.Answer{Results: designtest.SearchResults(), Took: 18 * time.Millisecond}, gen: s.gen},
		{key: "jellyfin:2", answer: search.Answer{Err: designtest.ErrHTTP500, Took: 30 * time.Millisecond}, gen: s.gen},
	} {
		s.answer(&msg)
	}

	return s
}

// singleState returns a search scoped to Navidrome, which answered in 41 ms with one artist,
// three albums and twelve tracks. The panel is rows lines tall inside.
func singleState(t *testing.T, rows int) *State {
	t.Helper()

	board := designtest.SearchResults()
	found := sources.Results{
		Artists: []sources.Artist{{Source: "navidrome:1", Ref: "ar-1", Name: "Boards of Canada", Albums: 9}},
		Albums:  slices.Clone(board.Albums[:3]),
		Tracks:  slices.Clone(board.Tracks[:12]),
	}

	s := newState(t, designtest.IdleSearchMembers(t))
	s.Resize(rows)
	require.NotNil(t, s.setQuery("boards"))

	answers := answersOf(t, s.tick(tickOf(t, s.setScope("navidrome:1"))))
	require.Len(t, answers, 1)

	answers[0].answer = search.Answer{Results: found, Took: 41 * time.Millisecond}
	s.answer(&answers[0])

	return s
}

// tickOf runs a command that delivers a tickMsg and returns the tick.
func tickOf(t *testing.T, cmd tea.Cmd) tickMsg {
	t.Helper()
	require.NotNil(t, cmd)

	msg, ok := cmd().(tickMsg)
	require.True(t, ok, "the command delivers a tick")

	return msg
}

// answersOf runs commands that each deliver an answerMsg and returns the answers.
func answersOf(t *testing.T, cmds []tea.Cmd) []answerMsg {
	t.Helper()

	msgs := make([]answerMsg, 0, len(cmds))

	for _, cmd := range cmds {
		msg, ok := cmd().(answerMsg)
		require.True(t, ok, "the command delivers an answer")

		msgs = append(msgs, msg)
	}

	return msgs
}

// statuses returns the name and status of each group.
func statuses(s *State) map[string]groupStatus {
	out := make(map[string]groupStatus, len(s.groups))
	for _, group := range s.groups {
		out[group.source.Name] = group.status
	}

	return out
}

// TestMembersLive covers the sources a search asks being read from the source set at each query,
// in the design's order, so a source that joins the set is asked from the next query.
func TestMembersLive(t *testing.T) {
	t.Parallel()

	s := newState(t, nil)
	lineup, ok := s.deps.Lineup.(*fakeLineup)
	require.True(t, ok)

	assert.Empty(t, s.members())

	lineup.members = []search.Participant{
		{Searcher: nil, Key: "plex:4", Name: "Plex", InSearch: false},
		{Searcher: nil, Key: "jellyfin:2", Name: "Jellyfin", InSearch: true},
		{Searcher: nil, Key: "local", Name: "Local", InSearch: true},
	}

	keys := make([]string, 0, len(lineup.members))
	for _, member := range s.members() {
		keys = append(keys, member.Key)
	}

	assert.Equal(t, []string{"local", "jellyfin:2", "plex:4"}, keys)
	assert.Equal(t, "plex:4", lineup.members[0].Key, "the source set's own order stays")
}

// TestShowAndHide covers the view showing and hiding: Open shows it with the input in focus,
// FocusInput and Resume move the focus, Hide keeps the results, and Close ends the search and a
// find. A nil view never shows.
func TestShowAndHide(t *testing.T) {
	t.Parallel()

	var none *State

	assert.False(t, none.Showing())
	assert.False(t, none.Typing())

	s := newState(t, designtest.IdleSearchMembers(t))
	assert.False(t, s.Showing())

	s.Find("navidrome:1", search.KindAlbums)
	s.Open(10)
	assert.True(t, s.Showing())
	assert.True(t, s.Typing())
	assert.Equal(t, 10, s.rows)

	require.NotNil(t, s.setQuery("boards"))

	s.Resume(12)
	assert.True(t, s.Showing())
	assert.False(t, s.Typing())
	assert.Equal(t, 12, s.rows)

	s.FocusInput()
	assert.True(t, s.Typing())

	s.Hide()
	assert.False(t, s.Showing())
	assert.False(t, s.Typing(), "a hidden view's input has no focus")
	assert.True(t, s.Holds(), "hiding keeps the results")

	s.Close()
	assert.False(t, s.Holds(), "closing ends the search")
	assert.Empty(t, s.scope, "closing ends the find")
	assert.Equal(t, search.KindAll, s.kind)
}

// TestGone covers the check of the tracks that do not play in full: none without a check, and
// what the check says otherwise.
func TestGone(t *testing.T) {
	t.Parallel()

	track := sources.Track{Source: "soundcloud:6", Ref: "t1"}

	assert.False(t, newState(t, nil).gone(&track))

	held := newStateWith(t, nil, Deps{Gone: func(_, ref string) sources.Availability {
		if ref == "t1" {
			return sources.PreviewOnly
		}

		return sources.Available
	}})

	assert.True(t, held.gone(&track))
	assert.Equal(t, sources.PreviewOnly, held.availability(&track))
}
