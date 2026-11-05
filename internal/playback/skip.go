// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"strconv"
	"time"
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

// maxFailures is how many entries in a row may fail to open before playback gives up, so a
// queue of entries that all fail, such as the songs of a server that went away, stops rather
// than trying every one.
const maxFailures = 5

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

// Failed returns the entries an error names as failing to open or play, such as [State.Err],
// which names each entry that failed on the way to the current one.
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

// begin starts opening entry id at offset, to make it the only loaded track with the transport
// set to status, playing or paused. The track playing stops at once, so it never plays on out of
// sight. The state shows the entry as current and loading until it opens. Its position shows
// offset, or 0 while it is to start where its item resumes. A pause or a seek made meanwhile
// applies once it opens.
//
// When the entry fails to open, the entries after it in play order are tried where their items
// resume until one opens. Entries known to be unavailable are passed over. Playback gives up at
// the end of the queue or back at this entry. It also gives up once 5 entries in a row failed.
// The failures show in the state while the entry that opened plays, or once playback gives up.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens.
//   - id: the entry.
//   - offset: where to start it, or -1 for where its item resumes.
//   - status: [StatusPlaying] or [StatusPaused].
//
// Returns:
//   - error: [ErrNotFound] for an entry that is not queued.
func (c *Controller) begin(ctx context.Context, id uint64, offset time.Duration, status Status) error {
	entry, ok := c.queue.entry(id)
	if !ok {
		return ErrNotFound
	}

	c.stopPlayback()

	c.ended = nil
	c.state.Status = status
	c.state.Err = nil
	c.state.Current = id
	c.state.Position = max(offset, 0)
	c.state.Duration = entry.Item.Duration
	c.state.Gain = c.gainFor(id)

	c.openCurrent(ctx, &entry, offset, nil, id)

	return nil
}

// forgetFailures forgets the failures of entries that left the queue.
func (c *Controller) forgetFailures() {
	for id := range c.failures {
		if _, ok := c.queue.entry(id); !ok {
			delete(c.failures, id)
		}
	}
}

// moved updates the state for playback that moved by itself from entry from to entry to, or to
// 0 when the queue ran out. The failures of what playback skipped on the way replace the state's
// error: the stream of from that failed while it played, and the entries after it that failed to
// open. Any other failure is cleared, since playback has moved on from it.
//
// Parameters:
//   - from: the entry that was current.
//   - to: the entry now current, or 0.
//
// Returns:
//   - []error: the failures of what playback skipped, first first.
func (c *Controller) moved(from, to uint64) []error {
	failures := c.ended

	c.ended = nil

	if _, ok := c.queue.entry(from); ok && len(c.failures) > 0 {
		at := c.queue.following(from, c.state.Repeat, true)

		for range len(c.queue.order) {
			if at == 0 || at == to {
				break
			}

			if err, failed := c.failures[at]; failed {
				failures = append(failures, err)
			}

			at = c.queue.following(at, c.state.Repeat, false)
		}
	}

	c.state.Err = joined(failures)
	c.state.Current = to

	return failures
}

// setTransport starts output for [StatusPlaying] and pauses it for any other status.
//
// Parameters:
//   - status: [StatusPlaying] or [StatusPaused].
func (c *Controller) setTransport(status Status) {
	if status == StatusPlaying {
		c.sink.Play()
	} else {
		c.sink.Pause()
	}

	c.state.Status = status
}

// startPaused starts opening entry id at offset, to make it the only loaded track with output
// paused. The track playing stops at once. When the entry fails to open, the entries after it in
// play order are tried until one opens. A live stream opens only on resume.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens.
//   - id: the entry.
//   - offset: where to start it, or -1 for where its item resumes. A live stream shows it as its
//     position until it opens.
//
// Returns:
//   - error: [ErrNotFound] for an entry that is not queued.
func (c *Controller) startPaused(ctx context.Context, id uint64, offset time.Duration) error {
	return c.begin(ctx, id, offset, StatusPaused)
}

// startPlaying starts opening entry id at offset, to make it the only loaded track and play it.
// The track playing stops at once. When the entry fails to open, the entries after it in play
// order are tried until one opens.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens.
//   - id: the entry.
//   - offset: where to start it, or -1 for where its item resumes.
//
// Returns:
//   - error: [ErrNotFound] for an entry that is not queued.
func (c *Controller) startPlaying(ctx context.Context, id uint64, offset time.Duration) error {
	return c.begin(ctx, id, offset, StatusPlaying)
}

// openError wraps an entry's open failure as a [PlayError].
//
// Parameters:
//   - entry: the entry.
//   - err: the failure.
//
// Returns:
//   - error: the *PlayError.
func openError(entry *Entry, err error) error {
	return &PlayError{Err: err, Op: "open", Title: entry.Item.Title, ID: entry.ID}
}

// joined returns failures as one error: nil for none, the failure itself for one, and their
// join for more, which [errors.As] reads in order.
//
// Parameters:
//   - failures: the failures, first first.
//
// Returns:
//   - error: the error.
func joined(failures []error) error {
	switch len(failures) {
	case 0:
		return nil
	case 1:
		return failures[0]
	default:
		return errors.Join(failures...)
	}
}
