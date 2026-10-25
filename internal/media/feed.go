// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import "sync"

// LiveFeed carries what a live stream says about itself and what it has on air, from the readers
// of its connections to the player. A stream keeps one feed across its redials. SetTitle never
// blocks, so a reader calls it from its read-ahead goroutine, and the player takes the latest
// title when it looks.
type LiveFeed struct {
	// title is the latest title on air.
	title string
	// Info is what the stream said about itself as it opened. The source sets it before it hands
	// the stream over, and it stays as it is after.
	Info Live
	// mu guards title and fresh.
	mu sync.Mutex
	// fresh reports whether title came since the player last took it.
	fresh bool
}

// SetTitle records what the stream has on air now, in place of a title the player has not taken.
//
// Parameters:
//   - title: the title, such as Artist - Title.
func (f *LiveFeed) SetTitle(title string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.title, f.fresh = title, true
}

// Title takes the title set since the last call.
//
// Returns:
//   - string: the latest title.
//   - bool: whether a title came since the last call.
func (f *LiveFeed) Title() (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	fresh := f.fresh

	f.fresh = false

	return f.title, fresh
}
