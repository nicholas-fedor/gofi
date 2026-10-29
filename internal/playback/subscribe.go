// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"slices"
)

// Subscriber streams playback snapshots, as [Controller.Subscribe] does.
type Subscriber interface {
	// Subscribe delivers the latest snapshot, the current one first, until ctx is canceled.
	// Then it closes the channel.
	Subscribe(ctx context.Context) (<-chan State, error)
}

// The controller is what its followers subscribe to.
var _ Subscriber = (*Controller)(nil)

// Subscribe returns a channel that always holds the latest snapshot. Intermediate snapshots are
// dropped for slow readers. The channel is closed after ctx is canceled or the controller stops.
func (c *Controller) Subscribe(ctx context.Context) (<-chan State, error) {
	states := make(chan State, 1)

	err := c.view(ctx, func(context.Context) error {
		states <- c.snapshot()

		sub := &subscriber{ch: states, stop: nil}

		c.subs = append(c.subs, sub)

		// When ctx ends, hand the subscription back to this goroutine to close at once, even if
		// nothing is published. The handoff gives up when the controller stops.
		sub.stop = context.AfterFunc(ctx, func() {
			select {
			case c.unsubs <- sub:
			case <-c.done:
			}
		})

		return nil
	})
	if err != nil {
		return nil, err
	}

	return states, nil
}

// unsubscribe closes and forgets sub.
func (c *Controller) unsubscribe(sub *subscriber) {
	idx := slices.Index(c.subs, sub)
	if idx < 0 {
		return
	}

	c.subs = slices.Delete(c.subs, idx, idx+1)

	close(sub.ch)
}
