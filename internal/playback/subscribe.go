// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Subscriber streams playback snapshots.
type Subscriber interface {
	// Subscribe delivers the latest snapshot, the current one first, until ctx is canceled, and
	// then closes the channel.
	Subscribe(ctx context.Context) (<-chan State, error)
}

// subscriber receives the latest snapshot. stop cancels the close scheduled for when the
// subscriber's context ends.
type subscriber struct {
	ch   chan State
	stop func() bool
}

// subscribers hands each snapshot to the controller's subscribers. It holds no lock, so only the
// controller's goroutine may use it. A subscription whose context ended comes back to that
// goroutine on leaving.
type subscribers struct {
	// leaving receives each subscriber whose context ended, for the controller's goroutine to
	// remove.
	leaving chan *subscriber
	// stopped closes once the controller has stopped, which ends a handoff to leaving.
	stopped <-chan struct{}
	// list holds the subscribers.
	list []*subscriber
}

// The controller is what its followers subscribe to.
var _ Subscriber = (*Controller)(nil)

// Subscribe returns a channel whose next value is always the latest snapshot, since intermediate
// ones are dropped for slow readers. The channel is closed after ctx is canceled or the controller
// stops.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//
// Returns:
//   - <-chan State: the snapshots, starting with the current one.
//   - error: the controller has stopped or ctx ended.
func (c *Controller) Subscribe(ctx context.Context) (<-chan State, error) {
	var states <-chan State

	err := c.view(ctx, func(context.Context) error {
		first := c.snapshot()

		states = c.subs.add(ctx, &first)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return states, nil
}

// publish sends a new snapshot to every subscriber.
func (c *Controller) publish() {
	c.state.Version++

	snap := c.snapshot()

	c.subs.send(&snap)
}

// snapshot returns a copy of the state that callers cannot mutate.
//
// Returns:
//   - State: the state, with the queue in play order and what the current stream says about itself.
func (c *Controller) snapshot() State {
	st := c.state

	st.Queue = c.queue.Ordered()
	st.QueueVersion = c.queue.Version
	st.Shuffle = c.queue.Shuffle
	st.Output = c.sink.Device()
	st.StreamTitle, st.StreamArt = "", ""
	st.Stream = audio.Live{}

	if entry, ok := c.queue.Entry(st.Current); ok {
		var onAir audio.OnAir

		onAir, st.Stream = c.streams.Of(&entry.Item)
		st.StreamTitle, st.StreamArt = onAir.Title, onAir.Art
	}

	return st
}

// newSubscribers returns subscribers that have none yet.
//
// Parameters:
//   - stopped: closes once the controller has stopped.
//
// Returns:
//   - *subscribers: the subscribers.
func newSubscribers(stopped <-chan struct{}) *subscribers {
	return &subscribers{leaving: make(chan *subscriber), stopped: stopped, list: nil}
}

// add subscribes with first as the first snapshot. When ctx ends, the subscription is handed back
// on leaving to be closed at once, even if nothing is published. The handoff gives up once the
// controller stops.
//
// Parameters:
//   - ctx: the subscription's lifetime.
//   - first: the snapshot the subscriber gets first.
//
// Returns:
//   - <-chan State: the subscriber's channel, which always holds the latest snapshot.
func (s *subscribers) add(ctx context.Context, first *State) <-chan State {
	states := make(chan State, 1)
	states <- *first

	sub := &subscriber{ch: states, stop: nil}

	s.list = append(s.list, sub)

	leaving, stopped := s.leaving, s.stopped

	sub.stop = context.AfterFunc(ctx, func() {
		select {
		case leaving <- sub:
		case <-stopped:
		}
	})

	return states
}

// closeAll cancels every subscriber's handoff and closes its channel.
func (s *subscribers) closeAll() {
	for _, sub := range s.list {
		sub.stop()
		close(sub.ch)
	}

	s.list = nil
}

// remove closes and forgets sub.
//
// Parameters:
//   - sub: the subscriber.
func (s *subscribers) remove(sub *subscriber) {
	idx := slices.Index(s.list, sub)
	if idx < 0 {
		return
	}

	s.list = slices.Delete(s.list, idx, idx+1)

	close(sub.ch)
}

// send hands snap to every subscriber, replacing a snapshot it has not read yet.
//
// Parameters:
//   - snap: the snapshot.
func (s *subscribers) send(snap *State) {
	for _, sub := range s.list {
		// Only the controller's goroutine sends, so after draining there is room for the new value.
		select {
		case <-sub.ch:
		default:
		}

		sub.ch <- *snap
	}
}
