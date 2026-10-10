// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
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
		c.queue.keep(c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}

// Move moves the queue entry with id by offset places in the play order, as [State.Queue]
// lists it. A negative offset moves it toward the start, and the entry stops at either end.
// Any entry can move, the current one included, and playback is left as it is. With
// shuffle on, the entry moves within the shuffled order. Turning shuffle off then returns the
// queue to the order it was added in.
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
		if !c.queue.move(id, offset) {
			return ErrNotFound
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
		c.queue.shuffleAfter(c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}
