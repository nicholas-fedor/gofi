// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"sync"
	"time"
)

// Kept is one lookup a server driver keeps between requests, such as a server's music sections,
// for as long as the cache keeps its answers. Its zero value keeps nothing, and it is safe for
// concurrent use.
type Kept[T any] struct {
	// expires is when the value stops being fresh.
	expires time.Time
	// value is the kept value, while held reports one.
	value T
	// mu guards the fields.
	mu sync.Mutex
	// held reports whether a value is kept.
	held bool
}

// Forget drops the kept value. The next Load fetches it again.
func (k *Kept[T]) Forget() {
	k.mu.Lock()
	defer k.mu.Unlock()

	var zero T

	k.value, k.held, k.expires = zero, false, time.Time{}
}

// Load returns the kept value while it is fresh, or fetches it and keeps it for 10 minutes. A
// failed fetch keeps nothing. Callers share the kept value, so they must not change it.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - fetch: asks the server for the value.
//
// Returns:
//   - T: the value.
//   - error: the failure of the fetch.
//
//nolint:ireturn // T is the value type the driver names, not an interface.
func (k *Kept[T]) Load(ctx context.Context, fetch func(ctx context.Context) (T, error)) (T, error) {
	if value, ok := k.fresh(); ok {
		return value, nil
	}

	value, err := fetch(ctx)
	if err != nil {
		var zero T

		return zero, err
	}

	k.mu.Lock()

	k.value, k.held, k.expires = value, true, time.Now().Add(DefaultTTL)
	k.mu.Unlock()

	return value, nil
}

// fresh returns the kept value while it has not expired.
//
// Returns:
//   - T: the value, or the zero value.
//   - bool: whether a fresh value is kept.
//
//nolint:ireturn // T is the value type the driver names, not an interface.
func (k *Kept[T]) fresh() (T, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()

	if !k.held || !time.Now().Before(k.expires) {
		var zero T

		return zero, false
	}

	return k.value, true
}
