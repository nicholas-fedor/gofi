// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Answer is one source's reply to a search.
type Answer struct {
	// Err is why the source gave no matches, or nil. [Answer.Status] tells a source that did not
	// answer within its timeout. Err wraps the error of the caller's context when that context
	// ended first. Any other error is the source's own.
	Err error
	// Results are the matches by kind. They are empty when Err is set.
	Results catalog.Results
	// Took is how long the source took to answer, or 0 when it was not asked.
	Took time.Duration
}

// Participant is a source a search can ask.
type Participant struct {
	// Searcher answers the source's searches.
	Searcher source.Searcher
	// Key is the key the source is registered under in a [source.Registry], such as "local" or
	// "subsonic:3".
	Key string
	// Name is what the user calls the source, such as "attic".
	Name string
	// InSearch reports whether the source takes part in a search of every source. A search scoped
	// to the source searches it either way.
	InSearch bool
}

// Status is how a source answered a search.
type Status int

const (
	// StatusFound marks an answer with the source's matches, which may be none.
	StatusFound Status = iota + 1
	// StatusTimedOut marks a source that did not answer within its timeout.
	StatusTimedOut
	// StatusFailed marks a source whose search failed, or a search whose caller's context ended
	// before the source answered.
	StatusFailed
)

// Limits on the matches a search asks of each source.
const (
	// limitAll is the most matches of each kind asked of each source when every source is
	// searched. The Search view shows fewer.
	limitAll = 10
	// limitOne is the most matches of each kind asked of the one source in scope.
	limitOne = 50
)

// DefaultTimeout bounds a source's answer to a search when the caller sets no timeout of its
// own.
const DefaultTimeout = 5 * time.Second

// errTimedOut is wrapped by the error of a source that did not answer a search within its
// timeout.
var errTimedOut = errors.New("search timed out")

// ReportsStatus reports whether the answer tells whether its source is up. A canceled search
// says nothing about the source. Neither does one that ran out of time, because a slow source
// may still be up.
//
// Returns:
//   - bool: false when the error wraps [context.Canceled] or the source did not answer within its
//     timeout, and true otherwise.
func (a *Answer) ReportsStatus() bool {
	return !errors.Is(a.Err, context.Canceled) && !errors.Is(a.Err, errTimedOut)
}

// Status returns how the source answered.
//
// Returns:
//   - Status: [StatusFound] without an error, [StatusTimedOut] for an error that wraps
//     a timeout's, and [StatusFailed] for any other error.
func (a *Answer) Status() Status {
	switch {
	case a.Err == nil:
		return StatusFound
	case errors.Is(a.Err, errTimedOut):
		return StatusTimedOut
	default:
		return StatusFailed
	}
}

// Ask asks one source to search, within the timeout. It calls the source on the calling
// goroutine and starts no goroutine of its own. It cannot return before the source does, and
// the source must stop once its context is done.
//
// An answer that comes after the timeout counts as timed out, and its matches are dropped. A
// blank query or a limit below 1 asks nothing and gives an empty answer. A context that is
// already done asks nothing either and gives its error. The answer has only the matches of the
// kind asked for, whatever else the source found.
//
// Parameters:
//   - ctx: the caller's context. When it ends before the source answers, the answer reports its
//     error.
//   - src: the source to ask.
//   - query: the words to match.
//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
//   - limit: the most matches of each kind.
//   - timeout: bounds the source's answer, or 0 or less for [DefaultTimeout].
//
// Returns:
//   - Answer: the matches or the failure, and how long the source took.
func Ask(
	ctx context.Context, src source.Searcher, query string, kind catalog.Kind, limit int, timeout time.Duration,
) Answer {
	if strings.TrimSpace(query) == "" || limit <= 0 {
		return Answer{Err: nil, Results: catalog.Results{}, Took: 0}
	}

	if ctx.Err() != nil {
		return Answer{Err: stopped(ctx), Results: catalog.Results{}, Took: 0}
	}

	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	// timedOut is the cause of this call's own deadline. Each call makes its own, so the cause
	// of callCtx tells this deadline apart from the end of ctx.
	timedOut := fmt.Errorf("%w after %s", errTimedOut, timeout)

	callCtx, cancel := context.WithTimeoutCause(ctx, timeout, timedOut)
	defer cancel()

	start := time.Now()
	results, err := src.Search(callCtx, query, kind, limit)
	took := time.Since(start)

	err = answerError(callCtx, timedOut, err)
	if err != nil {
		return Answer{Err: err, Results: catalog.Results{}, Took: took}
	}

	return Answer{Err: nil, Results: kind.Keep(results), Took: took}
}

// Targets returns the participants a search asks, in a new slice. An empty scope selects every
// participant that is in search, in the order of all. Any other scope selects the one
// participant whose Key or Name it is, whether that participant is in search or not. A Key
// match comes before a Name match.
//
// Parameters:
//   - all: every participant, in display order.
//   - scope: the Key or Name of the one participant to ask, or "" for every one in search.
//
// Returns:
//   - []Participant: the participants to ask, empty when scope matches none.
func Targets(all []Participant, scope string) []Participant {
	if scope == "" {
		return slices.DeleteFunc(slices.Clone(all), func(p Participant) bool { return !p.InSearch })
	}

	i := slices.IndexFunc(all, func(p Participant) bool { return p.Key == scope })
	if i < 0 {
		i = slices.IndexFunc(all, func(p Participant) bool { return p.Name == scope })
	}

	if i < 0 {
		return nil
	}

	return []Participant{all[i]}
}

// Limit returns the most matches of each kind a search asks of each source it asks.
//
// Parameters:
//   - scope: the Key or Name of the one source to ask, or "" for every source in search, as
//     [Targets] takes it.
//
// Returns:
//   - int: 50 for a search scoped to one source, and 10 otherwise.
func Limit(scope string) int {
	if scope != "" {
		return limitOne
	}

	return limitAll
}

// Compare orders sources as their answers show, which is the order the sidebar lists them in:
// Local first, then by name. [source.CompareNamed] decides it.
//
// Parameters:
//   - left: one source.
//   - right: the other source.
//
// Returns:
//   - int: a negative number when left comes first, a positive one when right does, and 0
//     otherwise.
func Compare(left, right Participant) int {
	return source.CompareNamed(left.Key, left.Name, right.Key, right.Name)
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
//   - error: nil when the source answered in time without failing. When the deadline passed
//     first, timedOut wrapping err. When the caller's context ended first, the error of that
//     context. Otherwise err.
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
