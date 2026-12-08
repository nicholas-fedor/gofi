// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// Searcher is a scripted source that records the searches it is asked.
type Searcher struct {
	// Reply answers a search.
	Reply func(ctx context.Context) (catalog.Results, error)
	// queries are the queries of the searches so far.
	queries []string
	// limits are the limits of the searches so far.
	limits []int
	// mu guards queries and limits.
	mu sync.Mutex
}

// SearchAsker answers each source of a search with the answer scripted for its key, so the
// answer's time is the one a board shows. A source listed in Pending never answers: its ask
// waits for its context to end, as a source still searching does. Any other source is asked
// itself through [search.Ask]. A time scripted for its key replaces the time it took.
type SearchAsker struct {
	// Answers holds the scripted answers, by source key.
	Answers map[string]search.Answer
	// Took holds the scripted times of the sources asked themselves, by source key.
	Took map[string]time.Duration
	// Pending lists the keys of the sources that never answer.
	Pending []string
}

// Keys of the servers the search boards list, as the boards name them. The Jellyfin server is
// [accounts.JellyfinKey].
const (
	// SearchNavidromeKey is the key of the Navidrome server.
	SearchNavidromeKey = "subsonic:1"
	// SearchPlexKey is the key of the Plex server, which is out of search.
	SearchPlexKey = "plex:3"
)

// ErrHTTP500 is the error of a server that fails the search.
var ErrHTTP500 = errors.New("HTTP 500")

// The fakes serve the Search view's tests as sources and as the asker.
var _ source.Searcher = (*Searcher)(nil)

// Asked returns the queries and the limits of the searches so far.
//
// Returns:
//   - []string: the queries, in order.
//   - []int: the limits, in order.
func (f *Searcher) Asked() ([]string, []int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.queries), slices.Clone(f.limits)
}

// Search records the search and answers it with the scripted reply.
//
// Parameters:
//   - ctx: bounds the reply.
//   - query: the search text.
//   - _: the kind of match asked for, which the reply ignores.
//   - limit: the most matches of each kind.
//
// Returns:
//   - catalog.Results: the reply's matches.
//   - error: the reply's failure.
func (f *Searcher) Search(ctx context.Context, query string, _ catalog.Kind, limit int) (catalog.Results, error) {
	f.mu.Lock()

	f.queries = append(f.queries, query)
	f.limits = append(f.limits, limit)
	f.mu.Unlock()

	return f.Reply(ctx)
}

// Ask answers with the answer scripted for the target's key. For a pending source it waits for
// ctx to end. It asks any other source itself within [search.DefaultTimeout], and gives the answer
// the time scripted for its key, if any.
//
// Parameters:
//   - ctx: bounds the ask.
//   - target: the source to ask.
//   - query: the search text.
//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
//   - limit: the most matches of each kind.
//
// Returns:
//   - search.Answer: the answer.
func (a SearchAsker) Ask(
	ctx context.Context, target search.Participant, query string, kind catalog.Kind, limit int,
) search.Answer {
	if answer, ok := a.Answers[target.Key]; ok {
		return answer
	}

	if slices.Contains(a.Pending, target.Key) {
		<-ctx.Done()

		return search.Answer{Results: catalog.Results{}, Err: fmt.Errorf("pending: %w", ctx.Err()), Took: 0}
	}

	answer := search.Ask(ctx, target.Searcher, query, kind, limit, search.DefaultTimeout)
	if took, ok := a.Took[target.Key]; ok {
		answer.Took = took
	}

	return answer
}

// AnswerWith returns a reply that, after a delay, returns the matches or fails with the error
// passed in. It fails with the context's error when the context ends first.
//
// Parameters:
//   - delay: how long the reply takes.
//   - found: the matches.
//   - err: the failure, or nil.
//
// Returns:
//   - func(context.Context) (catalog.Results, error): the reply.
func AnswerWith(delay time.Duration, found catalog.Results, err error) func(context.Context) (catalog.Results, error) {
	return func(ctx context.Context) (catalog.Results, error) {
		select {
		case <-time.After(delay):
			return found, err
		case <-ctx.Done():
			return catalog.Results{}, fmt.Errorf("fake: %w", ctx.Err())
		}
	}
}

// Hangs is a reply that waits for its context to end, as a server that never answers does.
//
// Parameters:
//   - ctx: ends the wait.
//
// Returns:
//   - catalog.Results: no matches.
//   - error: the context's error.
func Hangs(ctx context.Context) (catalog.Results, error) {
	<-ctx.Done()

	return catalog.Results{}, fmt.Errorf("fake: %w", ctx.Err())
}

// TimedOut returns the answer of a source that did not answer a search within its timeout, as
// [search.Ask] gives it.
//
// The source waits for its context to end, and the search allows it a nanosecond.
//
// Parameters:
//   - ctx: bounds the search.
//
// Returns:
//   - search.Answer: the answer, whose status is [search.StatusTimedOut].
func TimedOut(ctx context.Context) search.Answer {
	hung := &Searcher{Reply: Hangs, queries: nil, limits: nil, mu: sync.Mutex{}}

	return search.Ask(ctx, hung, "timed out", catalog.KindAll, 1, time.Nanosecond)
}

// SearchMembers returns the sources the search boards show, out of order: Local, Jellyfin and
// Navidrome in search, and Plex out of it.
//
// Parameters:
//   - local: the local files' searcher.
//   - jellyfin: the Jellyfin server's searcher.
//   - navidrome: the Navidrome server's searcher.
//   - plex: the Plex server's searcher.
//
// Returns:
//   - []search.Participant: the sources.
func SearchMembers(local, jellyfin, navidrome, plex source.Searcher) []search.Participant {
	return []search.Participant{
		{Searcher: plex, Key: SearchPlexKey, Name: "Plex", InSearch: false},
		{Searcher: navidrome, Key: SearchNavidromeKey, Name: "Navidrome", InSearch: true},
		{Searcher: local, Key: source.LocalKey, Name: "Local", InSearch: true},
		{Searcher: jellyfin, Key: accounts.JellyfinKey, Name: "Jellyfin", InSearch: true},
	}
}

// IdleSearchMembers returns the search boards' sources with fakes that find nothing, and Plex as
// a mock that fails the test if it is asked.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []search.Participant: the sources.
func IdleSearchMembers(t *testing.T) []search.Participant {
	t.Helper()

	nothing := func() *Searcher {
		return &Searcher{Reply: AnswerWith(0, catalog.Results{}, nil), queries: nil, limits: nil, mu: sync.Mutex{}}
	}

	return SearchMembers(nothing(), nothing(), nothing(), mocks.NewMockSearcher(t))
}
