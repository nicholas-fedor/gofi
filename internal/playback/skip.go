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

// begin opens entry id at offset, makes it the only loaded track and sets the transport to
// status, playing or paused.
//
// When the entry fails to open, the track playing stops at once, so it never plays on out of
// sight. The entries after it in play order are then tried from their start until one opens,
// and their failures show in the state while it plays. Playback gives up at the end of the
// queue, back at the entry it started from, or once maxFailures entries in a row failed. It then
// stops with the chosen entry current and the failures in the state, and Resume tries that
// entry again.
//
// Parameters:
//   - ctx: bounds the opens.
//   - id: the entry.
//   - offset: where to start it.
//   - status: [StatusPlaying] or [StatusPaused].
//
// Returns:
//   - error: [ErrNotFound] for an entry that is not queued, or the failures when nothing opened.
func (c *Controller) begin(ctx context.Context, id uint64, offset time.Duration, status Status) error {
	chosen, ok := c.queue.entry(id)
	if !ok {
		return ErrNotFound
	}

	var failures []error

	for at := id; ; {
		err := c.load(ctx, at, offset)
		if err == nil {
			c.state.Err = joined(failures)
			c.setTransport(status)
			c.syncNext(ctx)

			return nil
		}

		if len(failures) == 0 {
			c.stopPlayback()
		}

		c.failures[at] = err
		failures = append(failures, err)

		next := c.queue.following(at, c.state.Repeat, false)
		if next == 0 || next == id || len(failures) >= maxFailures {
			c.resumeAt = 0
			c.state.Current = id
			c.state.Duration = chosen.Item.Duration
			c.state.Err = joined(failures)

			return c.state.Err
		}

		at, offset = next, 0
	}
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
// open. Any other failure no longer applies.
//
// Parameters:
//   - from: the entry that was current.
//   - to: the entry now current, or 0.
func (c *Controller) moved(from, to uint64) {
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

// startPaused opens entry id at offset, makes it the only loaded track, and leaves output
// paused. An entry that fails to open is handled as begin describes.
//
// Parameters:
//   - ctx: bounds the opens.
//   - id: the entry.
//   - offset: where to start it.
//
// Returns:
//   - error: the failure begin returns.
func (c *Controller) startPaused(ctx context.Context, id uint64, offset time.Duration) error {
	return c.begin(ctx, id, offset, StatusPaused)
}

// startPlaying opens entry id at offset, makes it the only loaded track, and plays it. An entry
// that fails to open is handled as begin describes.
//
// Parameters:
//   - ctx: bounds the opens.
//   - id: the entry.
//   - offset: where to start it.
//
// Returns:
//   - error: the failure begin returns.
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
