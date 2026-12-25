// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Kept is one lookup a server driver keeps between requests, such as a server's music sections, for
// as long as the cache keeps its answers. Its zero value keeps nothing, and it is safe for
// concurrent use.
type Kept[T any] struct {
	// last is the fetch whose value was kept last, or nil. Its freshness says whether Load may still use it.
	last *load[T]
	// running is the fetch that runs, or nil.
	running *load[T]
	// mu guards last and running.
	mu sync.Mutex
}

// load is one fetch, which every Load that comes while it runs waits for.
type load[T any] struct {
	// freshness is how long the value is fresh.
	freshness *freshness
	// err is the failure of the fetch, or nil. It is set before done closes, as value and abandoned are.
	err error
	// value is the fetched value, or the zero value for a fetch that failed.
	value T
	// done closes when the fetch ends.
	done chan struct{}
	// abandoned reports whether the fetch ended because its own caller gave up on it.
	abandoned bool
}

// freshness is how long a fetched value is fresh. A cached answer made from the value has it too, which
// leaves the value itself to the garbage collector.
type freshness struct {
	// expires is when the value goes stale. It is set before the fetch ends.
	expires time.Time
	// dropped reports whether Forget dropped the value or a newer one took its place.
	dropped atomic.Bool
}

// lookups are the kept values one call to a source used, by how long they are fresh. They are safe for
// concurrent use, since a source may make several lookups at once.
type lookups struct {
	// used has the freshness of each value.
	used []*freshness
	// mu guards used.
	mu sync.Mutex
}

// lookupsKey is the context key of a call's lookups.
type lookupsKey struct{}

// Forget drops the kept value and the value of a running fetch. The next Load fetches again, and so does a
// call that waits for the running fetch. Last still returns the value that was kept.
func (k *Kept[T]) Forget() {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.last != nil {
		k.last.freshness.dropped.Store(true)
	}

	k.running = nil
}

// Last returns the value that was kept last, which may be stale or dropped. A driver reads from it how to open
// the items it listed from the value. Every value that Load or Renew returns was kept first.
//
// Returns:
//   - T: the value, or the zero value before the first one.
//
//nolint:ireturn // T is the value type the driver names, not an interface.
func (k *Kept[T]) Last() T {
	k.mu.Lock()
	defer k.mu.Unlock()

	if k.last == nil {
		var zero T

		return zero
	}

	return k.last.value
}

// Load returns the kept value while it is fresh, or fetches it and keeps it for 10 minutes unless
// the fetch fails. A Load that comes while another one fetches waits for that fetch, and fetches
// itself when the other's caller gave up. A Load whose value Forget dropped before it was kept loads again.
// Callers share the value, so they must not change it.
//
// An answer the source makes from the value goes stale with it in the cache [Wrap] puts in front of the
// source. It also goes stale once Renew or Forget drops the value.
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
	return k.lasting(ctx, time.Time{}, fetch)
}

// Renew fetches the value again and keeps it in place of the kept one. A connection's Check uses it, since
// a kept value does not show that the service still answers.
//
// A Renew that comes while a fetch runs waits for that fetch. Loads get the kept value while Renew fetches,
// and after its fetch failed.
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
func (k *Kept[T]) Renew(ctx context.Context, fetch func(ctx context.Context) (T, error)) (T, error) {
	// Only a value fetched from now on is fresh for that long.
	return k.lasting(ctx, time.Now().Add(DefaultTTL), fetch)
}

// lasting returns the kept value when it is fresh, now and past a time, or the value of a fetch.
//
// Parameters:
//   - ctx: bounds the fetch and the wait.
//   - until: the time, or the zero time for any fresh value.
//   - fetch: asks the server for the value.
//
// Returns:
//   - T: the value.
//   - error: the failure of the fetch, or the cause of ctx when it ended the wait.
//
//nolint:ireturn // T is the value type the driver names, not an interface.
func (k *Kept[T]) lasting(
	ctx context.Context, until time.Time, fetch func(ctx context.Context) (T, error),
) (T, error) {
	for {
		one, first := k.claim(ctx, until)
		if first {
			k.run(ctx, one, fetch)
		}

		err := one.wait(ctx)
		if err != nil {
			var zero T

			return zero, err
		}

		dropped := one.err == nil && one.freshness.dropped.Load()
		if !dropped && (first || !one.abandoned) {
			one.record(ctx)

			return one.value, one.err
		}
	}
}

// claim returns the fetch to answer from, and starts a new one when neither the kept value nor a running
// fetch will do. The call that joins a running fetch counts as [source.Answered] with it.
//
// Parameters:
//   - ctx: the context of the call.
//   - until: the time the kept value has to be fresh past, or the zero time for any fresh value.
//
// Returns:
//   - *load[T]: the fetch, which may still run.
//   - bool: whether it is new, which leaves it to the caller to run.
func (k *Kept[T]) claim(ctx context.Context, until time.Time) (*load[T], bool) {
	k.mu.Lock()
	defer k.mu.Unlock()

	// The value may have gone stale while the call waited for an earlier fetch.
	if k.last != nil && k.last.freshness.lasts(time.Now()) && k.last.freshness.lasts(until) {
		return k.last, false
	}

	if k.running != nil {
		source.Answered(ctx)

		return k.running, false
	}

	var zero T

	k.running = &load[T]{
		freshness: &freshness{expires: time.Time{}, dropped: atomic.Bool{}}, err: nil, value: zero,
		done: make(chan struct{}), abandoned: false,
	}

	return k.running, true
}

// end keeps the value of a fetch that ended well, unless Forget dropped the fetch, and lets the
// Loads that wait for it go on. A fetch that failed leaves the value kept before it.
//
// Parameters:
//   - one: the fetch.
func (k *Kept[T]) end(one *load[T]) {
	k.mu.Lock()
	defer k.mu.Unlock()

	switch {
	case k.running != one:
		one.freshness.dropped.Store(true)
	case one.err != nil || one.abandoned:
		k.running = nil
	default:
		if k.last != nil {
			k.last.freshness.dropped.Store(true)
		}

		k.last, k.running = one, nil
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
		one.value, one.freshness.expires = value, time.Now().Add(DefaultTTL)
	}

	one.err, one.abandoned = err, err != nil && ctx.Err() != nil
}

// record adds the value to the lookups of the call it is for. The fetch has ended.
//
// Parameters:
//   - ctx: the context of the call, which has lookups when a cache made it.
func (l *load[T]) record(ctx context.Context) {
	call, ok := ctx.Value(lookupsKey{}).(*lookups)
	if !ok || l.err != nil {
		return
	}

	call.mu.Lock()
	defer call.mu.Unlock()

	call.used = append(call.used, l.freshness)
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

// lasts reports whether the value is fresh past a time.
//
// Parameters:
//   - until: the time.
//
// Returns:
//   - bool: whether it is.
func (f *freshness) lasts(until time.Time) bool {
	return !f.dropped.Load() && until.Before(f.expires)
}

// recording returns the context to call a source with. The lookups the call uses record themselves in it.
//
// Parameters:
//   - ctx: the context of the caller.
//
// Returns:
//   - [context.Context]: the context.
func recording(ctx context.Context) context.Context {
	return context.WithValue(ctx, lookupsKey{}, &lookups{used: nil, mu: sync.Mutex{}})
}

// recorded returns how long the lookups a call used are fresh.
//
// Parameters:
//   - ctx: the context the call was made with. The call has ended.
//
// Returns:
//   - []*freshness: the freshness of each lookup, or nil for a call that used none.
func recorded(ctx context.Context) []*freshness {
	call, ok := ctx.Value(lookupsKey{}).(*lookups)
	if !ok {
		return nil
	}

	call.mu.Lock()
	defer call.mu.Unlock()

	return slices.Clone(call.used)
}
