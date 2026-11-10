// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback/open"
)

// Clear removes every queue entry except the current one, which is left as it is, whether
// playing, paused or stopped. That clears both the played entries and the ones up next. With no
// current entry, the queue is emptied.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) Clear(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.Keep(c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}

// Move moves the queue entry with id by offset places in the play order, as [State.Queue]
// lists it. A negative offset moves it toward the start, and the entry stops at either end.
// Any entry can move, the current one included. Playback is left as it is. With shuffle on, the
// entry moves within the shuffled order. Turning shuffle off then returns the queue to the order
// it was added in.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the entry to move.
//   - offset: how many places to move it, negative to move it up.
//
// Returns:
//   - error: [ErrNotFound] for an unknown entry, or the controller has stopped or ctx ended.
func (c *Controller) Move(ctx context.Context, id uint64, offset int) error {
	return c.do(ctx, func(ctx context.Context) error {
		if !c.queue.Move(id, offset) {
			return ErrNotFound
		}

		c.syncNext(ctx)

		return nil
	})
}

// RemoveSource removes the queue entries of the source with key, such as a source the user
// removed, in one command. The current entry goes last, so when it is the source's, the entry
// of another source after it plays where its item resumes, paused when playback is paused. When
// none follows, playback stops and the state's error is cleared.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the source's key.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) RemoveSource(ctx context.Context, key string) error {
	return c.do(ctx, func(ctx context.Context) error {
		current, playing := c.queue.Entry(c.state.Current)

		c.queue.RemoveSource(key, c.state.Current)

		if playing && current.Item.Source == key {
			return c.removeCurrent(ctx)
		}

		c.syncNext(ctx)

		return nil
	})
}

// Reshuffle shuffles the entries up next once. The played entries and the current one keep
// their places, and the shuffle mode stays as it is. With no current entry, every entry is
// shuffled.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) Reshuffle(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.ShuffleAfter(c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}

// removeCurrent removes the current entry and plays the one after it where its item resumes,
// paused when playback is paused. When none follows, it stops and clears the state's error.
//
// Parameters:
//   - ctx: bounds the open of the entry that follows.
//
// Returns:
//   - error: the open failure.
func (c *Controller) removeCurrent(ctx context.Context) error {
	id := c.state.Current
	next := c.queue.Following(id, c.state.Repeat, false)
	c.queue.Remove(id)

	if next == 0 || next == id {
		c.stopPlayback()

		c.ended = nil
		c.state.Err = nil
		c.state.Current = 0

		return nil
	}

	if c.state.Status == StatusPaused {
		return c.startPaused(ctx, next, open.AtResume)
	}

	return c.startPlaying(ctx, next, open.AtResume)
}
