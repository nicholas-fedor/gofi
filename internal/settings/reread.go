// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"slices"
	"time"
)

// reread paces the reads that follow a failed one. The settings share it, since a database that
// cannot be read fails them all.
type reread struct {
	// signaled is when the last wait ended, or zero before the first.
	signaled time.Time
	// keys are the settings to read again once the wait that runs now ends, or empty for no wait.
	keys []string
	// wait is how long the next wait lasts, when a read fails within that time of signaled.
	wait time.Duration
}

const (
	// firstReread is the wait after the first failed read.
	firstReread = 5 * time.Second
	// rereadLimit is the longest wait.
	rereadLimit = 5 * time.Minute
	// rereadFactor is how much longer each wait is than the one before.
	rereadFactor = 2
)

// unread has the followers of settings read them again after a wait, since a read of them failed.
// Settings without followers and a read that ended with its context are left alone.
//
// Each wait is twice the one before, up to 5 minutes. The waits start over at 5 seconds once reads
// have worked for as long as the next wait would last.
//
// Parameters:
//   - ctx: the context of the read.
//   - keys: the settings.
func (s *Settings) unread(ctx context.Context, keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	followed := slices.ContainsFunc(s.watchers, func(w *watcher) bool { return w.follows(keys) })
	if !followed || ctx.Err() != nil {
		return
	}

	waiting := len(s.again.keys) > 0

	for _, key := range keys {
		if !slices.Contains(s.again.keys, key) {
			s.again.keys = append(s.again.keys, key)
		}
	}

	if waiting {
		return
	}

	if time.Since(s.again.signaled) > s.again.wait {
		s.again.wait = firstReread
	}

	time.AfterFunc(s.again.wait, func() {
		s.mu.Lock()

		due := s.again.keys

		s.again = reread{signaled: time.Now(), keys: nil, wait: min(s.again.wait*rereadFactor, rereadLimit)}

		s.mu.Unlock()
		s.changed(due...)
	})
}
