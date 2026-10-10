// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"slices"
)

// Changes returns a channel that receives a value after each change this Settings makes through
// Set, Reset or Import, so a running gofi applies a setting the moment it changes. Changes that
// arrive while the receiver is busy collapse into one value, so the receiver reads the settings
// again rather than counting changes. The channel is closed once ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//
// Returns:
//   - <-chan struct{}: the channel, with room for one value.
func (s *Settings) Changes(ctx context.Context) <-chan struct{} {
	watcher := make(chan struct{}, 1)

	s.mu.Lock()

	s.watchers = append(s.watchers, watcher)
	s.mu.Unlock()

	// The watcher leaves the list and closes in one step under the lock, so no change is ever
	// sent on it once it is closed.
	context.AfterFunc(ctx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		s.watchers = slices.DeleteFunc(s.watchers, func(ch chan struct{}) bool { return ch == watcher })

		close(watcher)
	})

	return watcher
}

// changed tells every watcher that a setting changed, without waiting for any of them.
func (s *Settings) changed() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, watcher := range s.watchers {
		select {
		case watcher <- struct{}{}:
		default:
		}
	}
}
