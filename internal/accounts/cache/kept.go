// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Kept is one lookup a server driver keeps between requests, such as a server's music sections, for
// as long as the cache keeps its answers. Its zero value keeps nothing, and it is safe for
// concurrent use.
type Kept[T any] struct {
	// last is the fetch that runs or whose value is kept, or nil.
	last *load[T]
	// mu guards last and when its value expires.
	mu sync.Mutex
}

// load is one fetch, which every Load that comes while it runs waits for.
type load[T any] struct {
	// expires is when the value stops being fresh, or the zero time while the fetch runs.
	expires time.Time
	// err is the failure of the fetch, or nil. It is set before done closes, as value and abandoned are.
	err error
	// value is the fetched value, or the zero value for a fetch that failed.
	value T
	// done closes when the fetch ends.
	done chan struct{}
	// abandoned reports whether the fetch ended because its own caller gave up on it.
	abandoned bool
}

// Forget drops the kept value for the next Load to fetch again. The Loads that wait for a running
// fetch still get its value, which is not kept.
func (k *Kept[T]) Forget() {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.last = nil
}

// Load returns the kept value while it is fresh, or fetches it and keeps it for 10 minutes unless
// the fetch fails. A Load that comes while another one fetches waits for that fetch, and fetches
// itself when the other's caller gave up. Callers share the value, so they must not change it.
//
// Parameters:
//   - ctx: bounds the fetch and the wait.
//   - fetch: asks the server for the value.
//
// Returns:
//   - T: the value.
//   - error: the failure of the fetch, or the cause of ctx when it ended the wait.
//
//nolint:ireturn // T is the value type the driver names, not an interface.
func (k *Kept[T]) Load(ctx context.Context, fetch func(ctx context.Context) (T, error)) (T, error) {
	for {
		one, first := k.claim()
		if first {
			k.run(ctx, one, fetch)

			return one.value, one.err
		}

		err := one.wait(ctx)
		if err != nil {
			var zero T

			return zero, err
		}

		if !one.abandoned {
			return one.value, one.err
		}
	}
}

// claim returns the fetch to answer from, and starts a new one when there is none.
//
// Returns:
//   - *load[T]: the fetch, which may still run.
//   - bool: whether it is new, which leaves it to the caller to run.
func (k *Kept[T]) claim() (*load[T], bool) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.last != nil && (k.last.expires.IsZero() || time.Now().Before(k.last.expires)) {
		return k.last, false
	}

	var zero T

	k.last = &load[T]{expires: time.Time{}, err: nil, value: zero, done: make(chan struct{}), abandoned: false}

	return k.last, true
}

// end keeps the value of a fetch that ended well, unless Forget dropped the fetch, and lets the
// Loads that wait for it go on.
//
// Parameters:
//   - one: the fetch.
func (k *Kept[T]) end(one *load[T]) {
	k.mu.Lock()
	defer k.mu.Unlock()

	switch {
	case one.err == nil && !one.abandoned:
		one.expires = time.Now().Add(DefaultTTL)
	case k.last == one:
		k.last = nil
	default:
		// Forget dropped the fetch already.
	}

	close(one.done)
}

// run runs a fetch to its end.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - one: receives how it ended.
//   - fetch: asks the server for the value.
func (k *Kept[T]) run(ctx context.Context, one *load[T], fetch func(ctx context.Context) (T, error)) {
	// A fetch that panics leaves the Loads that wait for it to fetch themselves.
	one.abandoned = true

	defer k.end(one)

	value, err := fetch(ctx)
	if err == nil {
		one.value = value
	}

	one.err, one.abandoned = err, err != nil && ctx.Err() != nil
}

// wait waits until the fetch ends.
//
// Parameters:
//   - ctx: cuts the wait short. A fetch that already ended needs no wait, even when ctx has ended.
//
// Returns:
//   - error: the cause of ctx when it ended first, or nil.
func (l *load[T]) wait(ctx context.Context) error {
	select {
	case <-l.done:
		return nil
	default:
	}

	select {
	case <-l.done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait for the server: %w", context.Cause(ctx))
	}
}
