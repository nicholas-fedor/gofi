// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"errors"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/refusal"
)

// PlayError reports a queue entry that would not play: it failed to open, or its stream failed
// while it played. Title is the entry's display title from its queue item, never error text,
// so a caller can name the entry to the listener.
type PlayError struct {
	// Err is the failure.
	Err error
	// Op is what failed: open or play.
	Op string
	// Title is the entry's display title.
	Title string
	// ID is the entry.
	ID uint64
}

// ErrNothingPlaying is returned by operations that need a current track. It is the caller's
// mistake.
var ErrNothingPlaying = refusal.New("nothing is playing")

// Error describes the failure, such as open "Angel": permission denied.
//
// Returns:
//   - string: the description.
func (e *PlayError) Error() string {
	return e.Op + " " + strconv.Quote(e.Title) + ": " + e.Err.Error()
}

// Unwrap returns the failure.
//
// Returns:
//   - error: the failure.
func (e *PlayError) Unwrap() error {
	return e.Err
}

// Failed returns the entries an error names as failing to open or play, such as the error of a
// playback state, which names each entry that failed on the way to the current one.
//
// Parameters:
//   - err: the error, or nil.
//
// Returns:
//   - []uint64: the ID of each entry a [*PlayError] names, in the error's order, or nil for none.
func Failed(err error) []uint64 {
	if multi, ok := err.(interface{ Unwrap() []error }); ok {
		failures := multi.Unwrap()
		ids := make([]uint64, 0, len(failures))

		for _, each := range failures {
			ids = append(ids, Failed(each)...)
		}

		return ids
	}

	if failure, ok := errors.AsType[*PlayError](err); ok {
		return []uint64{failure.ID}
	}

	return nil
}
