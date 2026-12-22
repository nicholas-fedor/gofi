// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// available reports every track as playing in full.
//
// Returns:
//   - catalog.Availability: always [catalog.Available].
func available(*catalog.Track) catalog.Availability {
	return catalog.Available
}

// restarted returns a list fitted to a panel rows lines tall, or with no limit for 0, and
// restarted for a search of members in scope. The members are ordered and narrowed to the scope
// as the Search view orders and narrows them.
//
// Parameters:
//   - t: the test.
//   - rows: how many lines the panel holds, or 0 for no limit.
//   - scope: the key of the source to search, or empty for every source.
//   - members: the sources to search.
//
// Returns:
//   - *List: the list.
func restarted(t *testing.T, rows int, scope string, members []search.Participant) *List {
	t.Helper()

	members = slices.Clone(members)
	slices.SortStableFunc(members, search.Compare)

	asked := search.Targets(members, scope)
	if scope != "" {
		members = asked
	}

	l := New(available, drivers)
	l.Fit(rows)
	l.Restart(scope, members, asked)

	return l
}

// boardList returns the results the 80x24 board shows for "boards". Local answered in 18 ms,
// Jellyfin failed with HTTP 500, Navidrome is still searching, and Plex is out of search. The panel
// is rows lines tall inside, or has no limit for 0.
//
// Parameters:
//   - t: the test.
//   - rows: how many lines fit inside the border, or 0 for no limit.
//
// Returns:
//   - *List: the list.
func boardList(t *testing.T, rows int) *List {
	t.Helper()

	l := restarted(t, rows, "", library.IdleSearchMembers(t))
	require.True(t, l.Answer("local", &search.Answer{Results: library.SearchResults(), Took: 18 * time.Millisecond}))
	require.True(t, l.Answer("jellyfin:2", &search.Answer{Err: library.ErrHTTP500, Took: 30 * time.Millisecond}))

	return l
}

// singleList returns the results of a search scoped to Navidrome, which answered in 41 ms with one
// artist, three albums, and twelve tracks. The panel is rows lines tall inside.
//
// Parameters:
//   - t: the test.
//   - rows: how many lines fit inside the border.
//
// Returns:
//   - *List: the list.
func singleList(t *testing.T, rows int) *List {
	t.Helper()

	board := library.SearchResults()
	found := catalog.Results{
		Artists: []catalog.Artist{{Source: "subsonic:1", Ref: "ar-1", Name: "Boards of Canada", Albums: 9}},
		Albums:  slices.Clone(board.Albums[:3]),
		Tracks:  slices.Clone(board.Tracks[:12]),
	}

	l := restarted(t, rows, "subsonic:1", library.IdleSearchMembers(t))
	require.True(t, l.Answer("subsonic:1", &search.Answer{Results: found, Took: 41 * time.Millisecond}))

	return l
}

// TestRestartAndAnswer covers the slots of a new search and the answers that fill them.
//
// Each member asked waits for its answer and the rest are out of search. An answer copies its
// matches and keeps its time, a failure keeps its error, and a second answer from a source or one
// from a source the list does not show is dropped. A restart with no members empties the list.
func TestRestartAndAnswer(t *testing.T) {
	t.Parallel()

	l := restarted(t, 0, "", library.IdleSearchMembers(t))

	statuses := func() map[string]groupStatus {
		out := map[string]groupStatus{}
		for _, group := range l.Groups() {
			out[group.Source.Name] = group.status
		}

		return out
	}

	assert.Empty(t, l.Scope())
	assert.Equal(t, map[string]groupStatus{
		"Local": statusSearching, "Jellyfin": statusSearching, "Navidrome": statusSearching, "Plex": statusOut,
	}, statuses())

	found := library.SearchResults()
	require.True(t, l.Answer("local", &search.Answer{Results: found, Took: 18 * time.Millisecond}))
	assert.False(t, l.Answer("local", &search.Answer{Results: catalog.Results{}}), "a second answer is dropped")
	assert.False(t, l.Answer("plex:4", &search.Answer{Results: found}), "a source out of search is not waited for")
	assert.False(t, l.Answer("nowhere", &search.Answer{Results: found}), "a source the list does not show")
	require.True(t, l.Answer("jellyfin:2", &search.Answer{Err: library.ErrHTTP500}))
	require.True(t, l.Answer("subsonic:1", &search.Answer{Err: library.TimedOut(t.Context()).Err}))

	groups := l.Groups()
	assert.Equal(t, found, groups[0].Results)
	assert.Equal(t, 18*time.Millisecond, groups[0].Took)
	require.ErrorIs(t, groups[1].Err, library.ErrHTTP500)
	assert.Equal(t, map[string]groupStatus{
		"Local": statusDone, "Jellyfin": statusFailed, "Navidrome": statusTimedOut, "Plex": statusOut,
	}, statuses())

	groups[0].status = statusOut
	assert.Equal(t, statusDone, l.Groups()[0].status, "the groups come back as a copy")

	l.Restart("subsonic:1", nil, nil)
	assert.Nil(t, l.Groups())
	assert.Equal(t, "subsonic:1", l.Scope())
}
