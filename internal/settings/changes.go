// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"slices"
)

// watcher is one receiver of [Settings.Changes].
type watcher struct {
	// ch receives a value after each change the watcher asked for.
	ch chan struct{}
	// keys are the settings the watcher follows, or none to follow every setting.
	keys []string
}

// Changes returns a channel that receives a value after each change this Settings makes through
// Set, Reset or Import, so a running gofi applies a setting the moment it changes. Given keys, the
// channel hears only of changes to those settings. Changes that arrive while the receiver is busy
// collapse into one value, so the receiver reads the settings again rather than counting changes.
// The channel is closed once ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//   - keys: the settings to follow, or none to follow every setting.
//
// Returns:
//   - <-chan struct{}: the channel, with room for one value.
func (s *Settings) Changes(ctx context.Context, keys ...string) <-chan struct{} {
	watch := &watcher{ch: make(chan struct{}, 1), keys: slices.Clone(keys)}

	s.mu.Lock()

	s.watchers = append(s.watchers, watch)
	s.mu.Unlock()

	context.AfterFunc(ctx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		s.watchers = slices.DeleteFunc(s.watchers, func(other *watcher) bool { return other == watch })

		close(watch.ch)
	})

	return watch.ch
}

// changed tells each watcher that follows one of keys, without waiting for any of them.
//
// Parameters:
//   - keys: the settings that changed.
func (s *Settings) changed(keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, watch := range s.watchers {
		if !watch.follows(keys) {
			continue
		}

		select {
		case watch.ch <- struct{}{}:
		default:
		}
	}
}

// follows reports whether the watcher hears of a change to any of keys.
//
// Parameters:
//   - keys: the settings that changed.
//
// Returns:
//   - bool: whether the watcher follows every setting or one of keys.
func (w *watcher) follows(keys []string) bool {
	if len(w.keys) == 0 {
		return true
	}

	return slices.ContainsFunc(keys, func(key string) bool { return slices.Contains(w.keys, key) })
}
