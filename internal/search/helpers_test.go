// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakeSource is a scripted source that records the search it is given.
type fakeSource struct {
	// reply answers a search.
	reply func(ctx context.Context) (catalog.Results, error)
	// query is the query of the last search.
	query string
	// budget is how long the last search had before its deadline.
	budget time.Duration
	// kind is the kind of the last search.
	kind catalog.Kind
	// limit is the limit of the last search.
	limit int
	// asked counts the searches.
	asked int
}

// want is what one Ask should give, and what its source should see.
type want struct {
	// results are the matches expected in the answer.
	results catalog.Results
	// err is the message of the answer's error, or "" for no error.
	err string
	// is lists errors the answer's error should wrap, beyond the timeout's error.
	is []error
	// took is how long the answer should say the source took.
	took time.Duration
	// budget is how long the source should have had before its deadline.
	budget time.Duration
	// asked is how many searches the source should see.
	asked int
	// timedOut reports whether the answer's error should wrap the timeout's error.
	timedOut bool
}

// Errors the scripted sources and callers use.
var (
	// errServer is the error of a server that fails the search.
	errServer = errors.New("search3: server answered 500")
	// errReplaced is the cause a caller cancels a search with when a newer query replaces it.
	errReplaced = errors.New("query replaced")
)

var _ source.Searcher = (*fakeSource)(nil)

// Search records the search and answers it with the scripted reply.
//
// Parameters:
//   - ctx: the search's context, whose deadline is recorded as the budget.
//   - query: the search text, recorded.
//   - kind: the kind of match asked for, recorded.
//   - limit: the most matches of each kind, recorded.
//
// Returns:
//   - catalog.Results: the scripted matches.
//   - error: the scripted failure.
func (f *fakeSource) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	f.asked++
	f.query, f.kind, f.limit = query, kind, limit

	if deadline, ok := ctx.Deadline(); ok {
		f.budget = time.Until(deadline)
	}

	return f.reply(ctx)
}

// check asserts that an answer, and what its source saw, match w.
//
// Parameters:
//   - t: the test, failed on a mismatch.
//   - w: the expected answer and what the source should see.
//   - src: the source the answer came from.
//   - got: the answer.
func check(t *testing.T, w *want, src *fakeSource, got Answer) {
	t.Helper()

	assert.Equal(t, w.results, got.Results)
	assert.Equal(t, w.took, got.Took)
	assert.Equal(t, w.asked, src.asked)

	if w.asked > 0 {
		assert.Equal(t, w.budget, src.budget)
	}

	if w.err == "" {
		require.NoError(t, got.Err)

		return
	}

	require.EqualError(t, got.Err, w.err)

	for _, target := range w.is {
		require.ErrorIs(t, got.Err, target)
	}

	if w.timedOut {
		require.ErrorIs(t, got.Err, errTimedOut)
	} else {
		require.NotErrorIs(t, got.Err, errTimedOut)
	}
}

// respond returns a reply that returns the matches after the delay, as a well-behaved source
// does. It fails with the context's error when the context ends first.
//
// Parameters:
//   - delay: how long the reply takes.
//   - found: the matches the reply returns.
//
// Returns:
//   - func(context.Context) (catalog.Results, error): the reply.
func respond(delay time.Duration, found catalog.Results) func(context.Context) (catalog.Results, error) {
	return func(ctx context.Context) (catalog.Results, error) {
		select {
		case <-time.After(delay):
			return found, nil
		case <-ctx.Done():
			return catalog.Results{}, fmt.Errorf("search3: %w", ctx.Err())
		}
	}
}

// ignore returns a reply that returns the matches after the delay, whatever its context does. A
// source that ignores its context does the same.
//
// Parameters:
//   - delay: how long the reply takes.
//   - found: the matches the reply returns.
//
// Returns:
//   - func(context.Context) (catalog.Results, error): the reply.
func ignore(delay time.Duration, found catalog.Results) func(context.Context) (catalog.Results, error) {
	return func(context.Context) (catalog.Results, error) {
		time.Sleep(delay)

		return found, nil
	}
}

// fail returns a reply that fails with err after delay, alongside the matches it found before it
// failed.
//
// Parameters:
//   - delay: how long the reply takes.
//   - err: the failure it returns.
//   - found: the matches it returns beside the failure.
//
// Returns:
//   - func(context.Context) (catalog.Results, error): the reply.
func fail(delay time.Duration, err error, found catalog.Results) func(context.Context) (catalog.Results, error) {
	return func(context.Context) (catalog.Results, error) {
		time.Sleep(delay)

		return found, err
	}
}

// hang is a reply that waits for its context to end and fails with the context's error. A
// request to a server that never answers does the same.
//
// Parameters:
//   - ctx: the search's context.
//
// Returns:
//   - catalog.Results: no matches.
//   - error: the context's error.
func hang(ctx context.Context) (catalog.Results, error) {
	<-ctx.Done()

	return catalog.Results{}, fmt.Errorf("search3: %w", ctx.Err())
}

// cancelAfter returns a parent that cancels the caller's context after delay.
//
// Parameters:
//   - delay: how long the context lasts.
//
// Returns:
//   - func(context.Context) (context.Context, context.CancelFunc): the parent.
func cancelAfter(delay time.Duration) func(context.Context) (context.Context, context.CancelFunc) {
	return func(ctx context.Context) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(ctx)
		time.AfterFunc(delay, cancel)

		return ctx, cancel
	}
}

// cancelCauseAfter returns a parent that cancels the caller's context with cause after delay.
//
// Parameters:
//   - delay: how long the context lasts.
//   - cause: the cause the context is canceled with.
//
// Returns:
//   - func(context.Context) (context.Context, context.CancelFunc): the parent.
func cancelCauseAfter(delay time.Duration, cause error) func(context.Context) (context.Context, context.CancelFunc) {
	return func(ctx context.Context) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancelCause(ctx)
		time.AfterFunc(delay, func() { cancel(cause) })

		return ctx, func() { cancel(nil) }
	}
}

// canceled is a parent whose context is canceled before the search starts.
//
// Parameters:
//   - ctx: the caller's context.
//
// Returns:
//   - context.Context: a context that is already canceled.
//   - context.CancelFunc: its cancel function.
func canceled(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	cancel()

	return ctx, cancel
}

// kindOfBlue returns the matches a Navidrome source finds for Kind of Blue.
//
// Returns:
//   - catalog.Results: the matches.
func kindOfBlue() catalog.Results {
	return catalog.Results{
		Artists: []catalog.Artist{{Source: "subsonic:3", Ref: "ar-1", Name: "Miles Davis", Albums: 4}},
		Albums: []catalog.Album{{
			Source: "subsonic:3", Ref: "al-1", Title: "Kind of Blue", Artist: "Miles Davis", Year: 1959,
			Tracks: 5, Duration: 45*time.Minute + 44*time.Second,
		}},
		Tracks: []catalog.Track{{
			Source: "subsonic:3", Ref: "tr-1", Title: "Blue in Green", Artist: "Miles Davis",
			Album: "Kind of Blue", Year: 1959, Duration: 5*time.Minute + 37*time.Second,
		}},
	}
}
