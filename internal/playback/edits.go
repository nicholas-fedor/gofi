// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Add appends items to the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - items: the tracks to append.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) Add(ctx context.Context, items []queue.Item) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.Add(items)
		c.syncNext(ctx)

		return nil
	})
}

// Clear removes every queue entry except the current one, which plays on, stays paused, or stays
// stopped. That clears both the played entries and the ones up next. With no current entry, the
// queue is emptied.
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

// Move moves the queue entry with id by offset places in the play order.
//
// A negative offset moves it toward the start, and the entry stops at either end. Any entry can
// move, the current one included, and playback is left as it is. With shuffle on, the entry moves
// within the shuffled order, and turning shuffle off returns the queue to the order it was added
// in.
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

// PlayNext adds items to play right after the current entry, in the order given, and leaves what
// plays as it is. With no current entry they play first, and nothing starts.
//
// Parameters:
//   - ctx: bounds the call.
//   - items: the tracks to add.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) PlayNext(ctx context.Context, items []queue.Item) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.AddAfter(items, c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}

// RemoveEntries removes the queue entries with ids, such as those the user picked, in one command.
//
// An ID the queue no longer holds is passed over. The current entry goes last, so when it is among
// them, the entry after it that stays plays where its item resumes, paused when playback is paused.
// When none follows, playback stops and the state's error is cleared.
//
// Parameters:
//   - ctx: bounds the call.
//   - ids: the entries' IDs.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) RemoveEntries(ctx context.Context, ids []uint64) error {
	return c.do(ctx, func(ctx context.Context) error {
		current := false

		for _, id := range ids {
			if id == c.state.Current {
				current = true

				continue
			}

			c.queue.Remove(id)
		}

		if current {
			return c.removeCurrent(ctx)
		}

		c.syncNext(ctx)

		return nil
	})
}

// RemoveSource removes the queue entries of the source with key, such as a source the user removed,
// in one command.
//
// The current entry goes last, so when it is the source's, the entry of another source after it
// plays where its item resumes, paused when playback is paused. When none follows, playback stops
// and the state's error is cleared.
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
