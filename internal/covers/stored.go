// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package covers

import "context"

// Stored tells of each cover the cache stores from now on, so a caller that found no file for a
// cover with [Cache.Path] knows to look again. A cover stored while the caller has not taken the
// last one yet is told of once: the caller looks for every cover it wants anyway. The channel
// closes when ctx ends.
//
// Parameters:
//   - ctx: ends the subscription.
//
// Returns:
//   - <-chan struct{}: receives once a cover is stored.
func (c *Cache) Stored(ctx context.Context) <-chan struct{} {
	// One slot keeps the latest news without making the store wait for the caller.
	stored := make(chan struct{}, 1)

	c.mu.Lock()

	c.watchers[stored] = struct{}{}
	c.mu.Unlock()

	context.AfterFunc(ctx, func() {
		c.mu.Lock()
		defer c.mu.Unlock()

		delete(c.watchers, stored)
		close(stored)
	})

	return stored
}

// tell tells every caller of [Cache.Stored] that a cover was stored, without waiting for any.
func (c *Cache) tell() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for stored := range c.watchers {
		select {
		case stored <- struct{}{}:
		default:
			// The caller has not taken the last news yet, which covers this one.
		}
	}
}
