// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestAsk covers Ask while the caller's context is not done:
//   - A source's matches pass through with how long it took.
//   - The source's own error passes through with any matches dropped.
//   - A source that misses its timeout counts as timed out, even when it answers late.
//   - A call that sets no timeout gets the default timeout.
//   - A blank query or a limit below 1 asks nothing.
func TestAsk(t *testing.T) {
	t.Parallel()

	// tests lists each source behavior and the answer Ask should give for it.
	tests := []struct {
		// name names the case.
		name string
		// query is the query to ask.
		query string
		// reply scripts the source.
		reply func(ctx context.Context) (catalog.Results, error)
		// want is the answer and what the source should see.
		want want
		// limit is the limit to ask with.
		limit int
		// timeout is the timeout to ask with.
		timeout time.Duration
	}{
		{
			name:    "answers with matches",
			query:   "kind of blue",
			limit:   10,
			timeout: 2 * time.Second,
			reply:   respond(18*time.Millisecond, kindOfBlue()),
			want:    want{results: kindOfBlue(), took: 18 * time.Millisecond, budget: 2 * time.Second, asked: 1},
		},
		{
			name:    "answers with no matches",
			query:   "zzz",
			limit:   50,
			timeout: 2 * time.Second,
			reply:   respond(5*time.Millisecond, catalog.Results{}),
			want:    want{took: 5 * time.Millisecond, budget: 2 * time.Second, asked: 1},
		},
		{
			name:    "source error passes through and drops its matches",
			query:   "miles",
			limit:   10,
			timeout: 2 * time.Second,
			reply:   fail(40*time.Millisecond, errServer, kindOfBlue()),
			want: want{
				err: "search3: server answered 500", is: []error{errServer}, took: 40 * time.Millisecond,
				budget: 2 * time.Second, asked: 1,
			},
		},
		{
			name:    "source that hangs times out",
			query:   "miles",
			limit:   10,
			timeout: 2 * time.Second,
			reply:   hang,
			want: want{
				err: "search timed out after 2s: search3: context deadline exceeded",
				is:  []error{context.DeadlineExceeded}, took: 2 * time.Second, budget: 2 * time.Second, asked: 1,
				timedOut: true,
			},
		},
		{
			name:    "late answer that ignored its deadline times out",
			query:   "miles",
			limit:   10,
			timeout: 2 * time.Second,
			reply:   ignore(3*time.Second, kindOfBlue()),
			want: want{
				err: "search timed out after 2s", took: 3 * time.Second, budget: 2 * time.Second, asked: 1,
				timedOut: true,
			},
		},
		{
			name:  "no timeout uses the default",
			query: "miles",
			limit: 10,
			reply: hang,
			want: want{
				err: "search timed out after 5s: search3: context deadline exceeded", took: DefaultTimeout,
				budget: DefaultTimeout, asked: 1, timedOut: true,
			},
		},
		{
			name:    "negative timeout uses the default",
			query:   "miles",
			limit:   10,
			timeout: -time.Second,
			reply:   respond(time.Millisecond, kindOfBlue()),
			want:    want{results: kindOfBlue(), took: time.Millisecond, budget: DefaultTimeout, asked: 1},
		},
		{
			name:    "blank query asks nothing",
			query:   " \t ",
			limit:   10,
			timeout: 2 * time.Second,
			reply:   respond(0, kindOfBlue()),
			want:    want{},
		},
		{
			name:    "zero limit asks nothing",
			query:   "miles",
			timeout: 2 * time.Second,
			reply:   respond(0, kindOfBlue()),
			want:    want{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				src := &fakeSource{reply: tt.reply}

				got := Ask(t.Context(), src, tt.query, catalog.KindAll, tt.limit, tt.timeout)

				check(t, &tt.want, src, got)

				if tt.want.asked > 0 {
					assert.Equal(t, tt.query, src.query)
					assert.Equal(t, tt.limit, src.limit)
				}
			})
		})
	}
}

// TestAskCallerEnds covers Ask when the caller's context ends:
//   - A cancel during the search, with or without a cause, reports the cancellation rather than
//     a timeout.
//   - A context that is already canceled asks nothing.
//   - A sooner deadline of the caller's own is not this source timing out.
//   - Whichever of the timeout and the cancel comes first decides an answer that comes after
//     both.
func TestAskCallerEnds(t *testing.T) {
	t.Parallel()

	// tests lists each way the caller's context ends and the answer Ask should give.
	tests := []struct {
		// name names the case.
		name string
		// parent derives the caller's context from the test's own and arranges for it to end. The
		// returned cancel releases it.
		parent func(ctx context.Context) (context.Context, context.CancelFunc)
		// reply scripts the source.
		reply func(ctx context.Context) (catalog.Results, error)
		// want is the answer and what the source should see.
		want want
		// timeout is the timeout to ask with.
		timeout time.Duration
	}{
		{
			name:    "canceled during the search",
			parent:  cancelAfter(time.Second),
			timeout: 2 * time.Second,
			reply:   hang,
			want: want{
				err: "search: context canceled", is: []error{context.Canceled}, took: time.Second,
				budget: 2 * time.Second, asked: 1,
			},
		},
		{
			name:    "canceled with a cause",
			parent:  cancelCauseAfter(time.Second, errReplaced),
			timeout: 2 * time.Second,
			reply:   hang,
			want: want{
				err: "search: context canceled: query replaced", is: []error{context.Canceled, errReplaced},
				took: time.Second, budget: 2 * time.Second, asked: 1,
			},
		},
		{
			name:    "canceled with a cause that wraps the cancel",
			parent:  cancelCauseAfter(time.Second, fmt.Errorf("query replaced: %w", context.Canceled)),
			timeout: 2 * time.Second,
			reply:   hang,
			want: want{
				err: "search: query replaced: context canceled", is: []error{context.Canceled},
				took: time.Second, budget: 2 * time.Second, asked: 1,
			},
		},
		{
			name:    "canceled before the search",
			parent:  canceled,
			timeout: 2 * time.Second,
			reply:   respond(0, kindOfBlue()),
			want:    want{err: "search: context canceled", is: []error{context.Canceled}},
		},
		{
			name: "caller's deadline comes first",
			parent: func(ctx context.Context) (context.Context, context.CancelFunc) {
				return context.WithTimeout(ctx, time.Second)
			},
			timeout: 2 * time.Second,
			reply:   hang,
			want: want{
				err: "search: context deadline exceeded", is: []error{context.DeadlineExceeded},
				took: time.Second, budget: time.Second, asked: 1,
			},
		},
		{
			name:    "canceled after the timeout passed",
			parent:  cancelAfter(3 * time.Second),
			timeout: 2 * time.Second,
			reply:   ignore(4*time.Second, kindOfBlue()),
			want: want{
				err: "search timed out after 2s", took: 4 * time.Second, budget: 2 * time.Second, asked: 1,
				timedOut: true,
			},
		},
		{
			name:    "canceled before a late answer",
			parent:  cancelAfter(time.Second),
			timeout: 2 * time.Second,
			reply:   ignore(3*time.Second, kindOfBlue()),
			want: want{
				err: "search: context canceled", is: []error{context.Canceled}, took: 3 * time.Second,
				budget: 2 * time.Second, asked: 1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := tt.parent(t.Context())
				defer cancel()

				src := &fakeSource{reply: tt.reply}

				check(t, &tt.want, src, Ask(ctx, src, "miles", catalog.KindAll, 10, tt.timeout))
			})
		})
	}
}

// TestAskKind covers a search of one kind. The source is asked for that kind, and the answer
// keeps that kind's matches alone, whatever else the source found. A search of every kind keeps
// every match.
func TestAskKind(t *testing.T) {
	t.Parallel()

	every := catalog.Results{
		Artists: []catalog.Artist{{Source: "local", Ref: "a", Name: "Massive Attack", Albums: 2}},
		Albums:  []catalog.Album{{Source: "local", Ref: "b", Title: "Blue Lines", Artist: "Massive Attack"}},
		Tracks:  []catalog.Track{{Source: "local", Ref: "c", Title: "Safe from Harm", Album: "Blue Lines"}},
		Playlists: []catalog.Playlist{
			{Source: "youtube:4", Ref: "PLd", Title: "Trip Hop Classics", Owner: "Trip Hop Nation", Count: 120, Smart: false, ReadOnly: false},
		},
	}

	for _, kind := range []catalog.Kind{
		catalog.KindAll, catalog.KindArtists, catalog.KindAlbums, catalog.KindTracks, catalog.KindPlaylists,
	} {
		t.Run(kind.String(), func(t *testing.T) {
			t.Parallel()

			src := &fakeSource{reply: func(context.Context) (catalog.Results, error) { return every, nil }}

			answer := Ask(t.Context(), src, "blue", kind, 10, 0)
			require.NoError(t, answer.Err)
			assert.Equal(t, kind, src.kind, "the source is asked for the kind")
			assert.Equal(t, kind.Keep(every), answer.Results)
		})
	}
}

// TestAnswerStatus covers how an answer tells of its source:
//   - An answer without an error found matches and tells that the source is up.
//   - An answer that timed out tells nothing about the source, even with the source's own error.
//   - A canceled search failed and tells nothing about the source.
//   - Any other error failed and tells that the source is down.
func TestAnswerStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// err is the answer's error.
		err error
		// status is how the source answered.
		status Status
		// reports is whether the answer tells whether the source is up.
		reports bool
	}{
		{name: "found", err: nil, status: StatusFound, reports: true},
		{name: "timed out", err: fmt.Errorf("%w after 5s", errTimedOut), status: StatusTimedOut, reports: false},
		{
			name:   "timed out with the source's error",
			err:    fmt.Errorf("%w after 5s: %w", errTimedOut, errServer),
			status: StatusTimedOut, reports: false,
		},
		{name: "canceled", err: fmt.Errorf("search: %w", context.Canceled), status: StatusFailed, reports: false},
		{name: "failed", err: errServer, status: StatusFailed, reports: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			answer := Answer{Err: tt.err, Results: catalog.Results{}, Took: 0}

			assert.Equal(t, tt.status, answer.Status())
			assert.Equal(t, tt.reports, answer.ReportsStatus())
		})
	}
}

// TestTargets covers how Targets selects:
//   - An empty scope selects the participants in search and keeps their order.
//   - A scope selects the one participant whose Key or Name it is, even when that participant is
//     out of search.
//   - A Key match comes before a Name match.
//   - A scope that matches no participant, or only part of a name, selects none.
func TestTargets(t *testing.T) {
	t.Parallel()

	// lineup is the participants the cases select from, in display order. The Name of the second
	// Navidrome server is "local", which is also the Key of the local files. A scope of "local"
	// matches both.
	lineup := []Participant{
		{Searcher: &fakeSource{}, Key: "local", Name: "Local", InSearch: true},
		{Searcher: &fakeSource{}, Key: "subsonic:3", Name: "attic", InSearch: true},
		{Searcher: &fakeSource{}, Key: "plex:7", Name: "plex", InSearch: false},
		{Searcher: &fakeSource{}, Key: "jellyfin:5", Name: "den", InSearch: true},
		{Searcher: &fakeSource{}, Key: "subsonic:9", Name: "local", InSearch: false},
	}

	// tests lists each participant list and scope, and the keys Targets should select.
	tests := []struct {
		// name names the case.
		name string
		// scope is the scope to select with.
		scope string
		// all is the participants to select from.
		all []Participant
		// want is the Key of each participant Targets should select, in order.
		want []string
	}{
		{
			name: "empty scope keeps the participants in search in order",
			all:  lineup,
			want: []string{"local", "subsonic:3", "jellyfin:5"},
		},
		{
			name: "empty scope with none in search",
			all:  []Participant{lineup[2], lineup[4]},
			want: []string{},
		},
		{
			name: "empty scope with no participants",
			all:  nil,
			want: []string{},
		},
		{
			name:  "scope by key out of search",
			scope: "plex:7",
			all:   lineup,
			want:  []string{"plex:7"},
		},
		{
			name:  "scope by name",
			scope: "attic",
			all:   lineup,
			want:  []string{"subsonic:3"},
		},
		{
			name:  "scope by name out of search",
			scope: "plex",
			all:   lineup,
			want:  []string{"plex:7"},
		},
		{
			name:  "key match comes before an earlier name match",
			scope: "local",
			all:   []Participant{lineup[4], lineup[0]},
			want:  []string{"local"},
		},
		{
			name:  "unknown scope",
			scope: "spotify",
			all:   lineup,
			want:  []string{},
		},
		{
			name:  "scope matches names exactly",
			scope: "Attic",
			all:   lineup,
			want:  []string{},
		},
		{
			name:  "scope matches whole names only",
			scope: "pap",
			all:   lineup,
			want:  []string{},
		},
		{
			name:  "scope with no participants",
			scope: "attic",
			all:   nil,
			want:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, keys(Targets(tt.all, tt.scope)))
		})
	}
}

// TestTargetsCopies covers Targets returning the participants themselves in a new slice, so a
// caller that changes what it was given leaves the full list alone.
func TestTargetsCopies(t *testing.T) {
	t.Parallel()

	// tests lists each scope, which selects through a different path.
	tests := []struct {
		// name names the case.
		name string
		// scope is the scope to select with.
		scope string
	}{
		{name: "every participant in search", scope: ""},
		{name: "one participant by key", scope: "subsonic:3"},
		{name: "one participant by name", scope: "attic"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			attic := &fakeSource{}
			all := []Participant{{Searcher: attic, Key: "subsonic:3", Name: "attic", InSearch: true}}

			got := Targets(all, tt.scope)
			require.Len(t, got, 1)
			assert.Same(t, attic, got[0].Searcher)

			got[0].InSearch = false

			assert.True(t, all[0].InSearch)
		})
	}
}

// keys returns the Key of each participant, in order, and an empty list for none.
//
// Parameters:
//   - participants: the participants.
//
// Returns:
//   - []string: the keys.
func keys(participants []Participant) []string {
	out := make([]string, 0, len(participants))
	for _, p := range participants {
		out = append(out, p.Key)
	}

	return out
}

// TestCompare covers how Compare orders the participants:
//   - Local comes first, whatever its name.
//   - The rest follow by name, ignoring case.
//   - Names that match ignoring case fall back to the name with its case, as the sidebar
//     orders them, before the key.
func TestCompare(t *testing.T) {
	t.Parallel()

	// all is the participants to sort, out of order. The names of two Navidrome servers differ
	// only in case, and Local's name would sort it last.
	all := []Participant{
		{Searcher: &fakeSource{}, Key: "subsonic:9", Name: "Attic", InSearch: true},
		{Searcher: &fakeSource{}, Key: "plex:7", Name: "Zebra", InSearch: false},
		{Searcher: &fakeSource{}, Key: "subsonic:3", Name: "attic", InSearch: true},
		{Searcher: &fakeSource{}, Key: "local", Name: "Zzz", InSearch: true},
		{Searcher: &fakeSource{}, Key: "jellyfin:5", Name: "den", InSearch: true},
	}

	slices.SortStableFunc(all, Compare)

	assert.Equal(t, []string{"local", "subsonic:9", "subsonic:3", "jellyfin:5", "plex:7"}, keys(all))
	assert.Zero(t, Compare(all[1], all[1]))
}

// TestLimit covers the limit a search asks each source by: 10 when every source is searched, and
// 50 when one source is in scope.
func TestLimit(t *testing.T) {
	t.Parallel()

	assert.Equal(t, limitAll, Limit(""))
	assert.Equal(t, limitOne, Limit("subsonic:3"))
	assert.Equal(t, limitOne, Limit("attic"))
}
