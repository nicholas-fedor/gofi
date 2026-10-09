// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Searcher finds the artists, albums and tracks of one source that match a query. It stays
// apart from [sources.Browser], so a source can be browsed before it can be searched.
type Searcher interface {
	// Search returns up to limit matches of each kind for query, in the source's own order of
	// relevance. Each match carries the source's key. It stops and returns an error once ctx is
	// done, and its refs and errors never carry credentials.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - query: the words to match, as the user typed them.
	//   - limit: the most artists, the most albums and the most tracks to return.
	//
	// Returns:
	//   - sources.Results: the matches by kind.
	//   - error: the failure to search.
	Search(ctx context.Context, query string, limit int) (sources.Results, error)
}

// Answer is one source's reply to a search.
type Answer struct {
	// Err is why the source gave no matches, or nil. It wraps [ErrTimedOut] when the source did
	// not answer within its timeout, and the error of the caller's context when that context
	// ended first. Any other error is the source's own.
	Err error
	// Results are the matches by kind. They are empty when Err is set.
	Results sources.Results
	// Took is how long the source took to answer, or 0 when it was not asked.
	Took time.Duration
}

// DefaultTimeout bounds a source's answer to a search when the caller sets no timeout of its
// own.
const DefaultTimeout = 5 * time.Second

// ErrTimedOut is wrapped by the error of a source that did not answer a search within its
// timeout.
var ErrTimedOut = errors.New("search timed out")

// Ask asks one source to search, within timeout. It calls src on the calling goroutine and
// starts no goroutine of its own, so it returns as soon as src does, and src must stop once its
// context is done.
//
// An answer that comes after the timeout counts as timed out, and its matches are dropped. A
// blank query or a limit below 1 asks nothing and gives an empty answer. A ctx that is already
// done asks nothing either and gives the context's error.
//
// Parameters:
//   - ctx: the caller's context. When it ends before src answers, the answer reports its error.
//   - src: the source to ask.
//   - query: the words to match.
//   - limit: the most matches of each kind.
//   - timeout: bounds the source's answer, or 0 or less for [DefaultTimeout].
//
// Returns:
//   - Answer: the matches or the failure, and how long the source took.
func Ask(ctx context.Context, src Searcher, query string, limit int, timeout time.Duration) Answer {
	if strings.TrimSpace(query) == "" || limit <= 0 {
		return Answer{Err: nil, Results: sources.Results{}, Took: 0}
	}

	if ctx.Err() != nil {
		return Answer{Err: stopped(ctx), Results: sources.Results{}, Took: 0}
	}

	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	// timedOut is the cause of this call's own deadline. Each call makes its own, so the cause
	// of callCtx tells this deadline apart from the end of ctx.
	timedOut := fmt.Errorf("%w after %s", ErrTimedOut, timeout)

	callCtx, cancel := context.WithTimeoutCause(ctx, timeout, timedOut)
	defer cancel()

	start := time.Now()
	results, err := src.Search(callCtx, query, limit)
	took := time.Since(start)

	err = answerError(callCtx, timedOut, err)
	if err != nil {
		return Answer{Err: err, Results: sources.Results{}, Took: took}
	}

	return Answer{Err: nil, Results: results, Took: took}
}

// answerError returns the error of an answer once its source has returned. The source's
// context decides it before the source's own error does, so an answer that comes after the
// context ended fails even when the source ignored the context and found matches.
//
// Parameters:
//   - ctx: the context the source searched under.
//   - timedOut: the cause of the context's own deadline.
//   - err: the source's error, or nil.
//
// Returns:
//   - error: nil when the source answered in time without failing, timedOut wrapping err when
//     the deadline passed first, the error of the caller's context when that ended first, and
//     err otherwise.
func answerError(ctx context.Context, timedOut, err error) error {
	cause := context.Cause(ctx)

	switch {
	case cause == nil:
		return err
	case !errors.Is(cause, timedOut):
		// The caller's context ended first, and ctx took its error and cause from it.
		return stopped(ctx)
	case err != nil:
		return fmt.Errorf("%w: %w", timedOut, err)
	default:
		return timedOut
	}
}

// stopped returns the error of a search whose caller's context ended before the source
// answered. It wraps the context's error and, when the context was canceled with a cause of its
// own, that cause too.
//
// Parameters:
//   - ctx: the context that ended.
//
// Returns:
//   - error: the error, wrapping [context.Canceled] or [context.DeadlineExceeded].
func stopped(ctx context.Context) error {
	ended, cause := ctx.Err(), context.Cause(ctx)
	if errors.Is(cause, ended) {
		return fmt.Errorf("search: %w", cause)
	}

	return fmt.Errorf("search: %w: %w", ended, cause)
}
