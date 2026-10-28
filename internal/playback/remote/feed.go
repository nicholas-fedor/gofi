// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// stateFilter picks the states a stream sends.
type stateFilter struct {
	// sentAt is when the last state was sent.
	sentAt time.Time
	// last is the last state sent.
	last Status
	// sent reports whether any state was sent.
	sent bool
}

// positionInterval is how often a stream reports a change of position alone.
const positionInterval = time.Second

// feed sends the state of a client that subscribed for every change, until ctx ends or a send
// fails. A change of position alone is sent at most once a second.
//
// Parameters:
//   - ctx: cancellation for the stream.
//   - send: sends one state.
//
// Returns:
//   - error: the subscribe or send failure, or nil once the states end.
func (d Deps) feed(ctx context.Context, send func(params any) error) error {
	states, err := d.Ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}

	var filter stateFilter

	for st := range states {
		next, ok := filter.next(&st, time.Now())
		if !ok {
			continue
		}

		err = send(&next)
		if err != nil {
			return err
		}
	}

	return nil
}

// next returns the wire form of st and whether to send it, which a change of position alone
// within a second of the last state sent is not. A state next returns as sent is the
// one the following calls compare with.
//
// Parameters:
//   - st: the snapshot.
//   - now: the time it arrived.
//
// Returns:
//   - Status: the wire form, when it is sent.
//   - bool: whether to send it.
func (f *stateFilter) next(st *playback.State, now time.Time) (Status, bool) {
	next := statusOf(st)

	if f.sent && samePosition(&f.last, &next) && now.Sub(f.sentAt) < positionInterval {
		return Status{}, false
	}

	f.last, f.sentAt, f.sent = next, now, true

	return next, true
}

// samePosition reports whether two states differ in nothing but the position and version.
//
// Parameters:
//   - a: one state.
//   - b: the other state.
//
// Returns:
//   - bool: whether only the position or version changed, if anything.
func samePosition(a, b *Status) bool {
	return a.Status == b.Status && a.Repeat == b.Repeat && a.Error == b.Error &&
		a.StreamTitle == b.StreamTitle && a.Current == b.Current && a.QueueVersion == b.QueueVersion &&
		a.DurationMs == b.DurationMs && a.Volume == b.Volume && a.Shuffle == b.Shuffle && a.Loading == b.Loading
}
