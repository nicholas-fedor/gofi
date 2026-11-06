// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestUpdate covers the messages the view handles. A tick starts the requests of its generation,
// and an answer lands in its group. Any other message is left to the caller.
func TestUpdate(t *testing.T) {
	t.Parallel()

	s := newState(t, designtest.IdleSearchMembers(t))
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
	assert.Equal(t, statusDone, statuses(s)["Local"])

	_, ok = s.Update(tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestSearchStatusReports covers an answer to the current query reporting to the lineup, so it
// sets its source's status as a page of albums does. Matches, refused credentials and a failure
// report. A search that timed out, a canceled search and an answer to an older query report
// nothing. The older answer does not land.
func TestSearchStatusReports(t *testing.T) {
	t.Parallel()

	timedOut := fmt.Errorf("%w after 5s", search.ErrTimedOut)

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
		{name: "failed", err: designtest.ErrHTTP500, reports: true},
		{name: "refused credentials", err: fmt.Errorf("search3: %w", source.ErrSignIn), reports: true},
		{name: "timed out", err: timedOut},
		{name: "canceled", err: fmt.Errorf("search: %w", context.Canceled)},
		{name: "older query", err: designtest.ErrHTTP500, stale: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newState(t, designtest.IdleSearchMembers(t))
			lineup, ok := s.deps.Lineup.(*fakeLineup)
			require.True(t, ok)

			require.NotNil(t, s.setQuery("boards"))

			gen := s.gen
			require.NotEmpty(t, s.tick(tickMsg{gen: gen}), "the tick starts the search")

			if tt.stale {
				s.setQuery("boards!")
			}

			s.Update(answerMsg{key: designtest.SearchNavidromeKey, answer: search.Answer{Err: tt.err}, gen: gen})

			err, reported := lineup.reports[designtest.SearchNavidromeKey]
			assert.Equal(t, tt.reports, reported)

			if reported {
				assert.Equal(t, tt.err, err)
			}

			if tt.stale {
				assert.Equal(t, statusSearching, statuses(s)["Navidrome"], "the older answer does not land")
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
