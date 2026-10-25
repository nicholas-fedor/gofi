// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// mailbox hands the watch's events to the dispatcher. Posting never waits: the events gather
// under the lock, and a one-slot channel wakes the dispatcher.
type mailbox struct {
	// wake receives a value when events or the end arrive.
	wake chan struct{}
	// events holds the events not taken yet, in order.
	events []event
	// mu guards events and ended.
	mu sync.Mutex
	// ended reports whether the watch ended.
	ended bool
}

// Run reports plays until ctx is canceled or the controller stops. Plays that count and are
// still waiting to be queued when it stops are queued before it returns.
//
// Parameters:
//   - ctx: cancellation for the scrobbler.
//   - ctrl: the controller to watch.
//   - deps: the database, the settings, the secrets store and the network.
//
// Returns:
//   - error: the subscription failure.
func Run(ctx context.Context, ctrl playback.Subscriber, deps *Deps) error {
	states, err := ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("scrobble: %w", err)
	}

	box := newMailbox()

	var wg sync.WaitGroup

	wg.Go(func() { newDispatcher(deps).run(ctx, box) })

	watch(ctx, states, box)
	box.end()
	wg.Wait()

	return nil
}

// newMailbox returns an empty mailbox.
//
// Returns:
//   - *mailbox: the mailbox.
func newMailbox() *mailbox {
	return &mailbox{wake: make(chan struct{}, 1), events: nil, mu: sync.Mutex{}, ended: false}
}

// end tells the dispatcher that no more events come.
func (m *mailbox) end() {
	m.mu.Lock()

	m.ended = true
	m.mu.Unlock()

	m.signal()
}

// post adds events for the dispatcher.
//
// Parameters:
//   - events: the events, in order.
func (m *mailbox) post(events []event) {
	m.mu.Lock()

	m.events = append(m.events, events...)
	m.mu.Unlock()

	m.signal()
}

// signal wakes the dispatcher without waiting.
func (m *mailbox) signal() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// take returns the events posted since the last take.
//
// Returns:
//   - []event: the events, in order.
//   - bool: whether the watch ended.
func (m *mailbox) take() ([]event, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	events := m.events

	m.events = nil

	return events, m.ended
}

// watch turns snapshots into events until the subscription closes or ctx ends. It does no I/O,
// so it keeps up with every snapshot it gets.
//
// Parameters:
//   - ctx: cancellation for the watch.
//   - states: the subscription.
//   - box: receives the events.
func watch(ctx context.Context, states <-chan playback.State, box *mailbox) {
	var count counter

	for {
		select {
		case <-ctx.Done():
			return
		case st, ok := <-states:
			if !ok {
				return
			}

			events := count.observe(&st, time.Now())
			if len(events) > 0 {
				box.post(events)
			}
		}
	}
}
