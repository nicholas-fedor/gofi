// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// stateFilter picks the states a stream sends.
type stateFilter struct {
	// sentAt is when the last state was sent.
	sentAt time.Time
	// last is the last state sent.
	last Status
	// held is the latest change of position alone held back, which is sent once a second has passed
	// since the last state sent.
	held Status
	// sent reports whether any state was sent.
	sent bool
	// holding reports whether held waits to be sent.
	holding bool
}

// steadyStatus is the part of a state that a change of position alone leaves as it is.
type steadyStatus struct {
	// status, repeat, err, title, and art are the state's Status, Repeat, Error, StreamTitle, and
	// StreamArt.
	status, repeat, err, title, art string
	// current and queue are the state's Current and QueueVersion.
	current, queue uint64
	// duration is the state's DurationMs.
	duration int64
	// volume is the state's Volume.
	volume float64
	// shuffle and loading are the state's Shuffle and Loading.
	shuffle, loading bool
}

// Intervals of following the state.
const (
	// positionInterval is how often a stream reports a change of position alone.
	positionInterval = time.Second
	// RetryInterval is how long a [Follow] waits before trying to reach gofi again.
	RetryInterval = time.Second
)

// Follow streams the state of the gofi running on a data directory to onState, and reconnects every
// retry until ctx is canceled.
//
// It calls onOffline once at the start while it cannot reach gofi, and once each time gofi goes away
// after its state was heard. It calls onOffline again when the reason changes meanwhile.
//
// A gofi that hangs up before its state is heard counts as not running. After another reason, a
// hang-up alone changes nothing, since a gofi with too many connections can hang up too.
//
// Parameters:
//   - ctx: cancellation for the follow.
//   - dataDir: the data directory override, or "" for the default.
//   - retry: how long to wait before reconnecting.
//   - onState: receives each state.
//   - onOffline: receives why gofi cannot be reached, which is [ipc.ErrNotRunning] or [ipc.ErrFull].
//
// Returns:
//   - error: nil when ctx was canceled, or a failure other than gofi going away.
func Follow(
	ctx context.Context, dataDir string, retry time.Duration,
	onState func(st *Status) error, onOffline func(reason error) error,
) error {
	// reported is the reason last given to onOffline, or nil at the start and once a state is heard.
	var reported error

	for {
		err := session.Running(ctx, dataDir, func(ctx context.Context, client *ipc.Client) error {
			// gofi counts as back once its state is heard, since a gofi that is stopping can still
			// answer the hello.
			return Remote{Client: client}.Follow(ctx, func(st *Status) error {
				reported = nil

				return onState(st)
			})
		})

		if ctx.Err() != nil {
			return nil //nolint:nilerr // Canceling ctx is how a follow ends, so its failure is expected.
		}

		reason := unreachable(err)
		if reason == nil {
			return err //nolint:wrapcheck // The connect and stream failures say what failed.
		}

		// Report each new reason once and then wait for gofi.
		if reported == nil || (!errors.Is(reason, reported) && !errors.Is(err, ipc.ErrClosed)) {
			reported = reason

			err = onOffline(reason)
			if err != nil {
				return err
			}
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(retry):
		}
	}
}

// unreachable returns why gofi cannot be reached for now, if that is how a connection to it ended.
//
// Parameters:
//   - err: how the connection ended.
//
// Returns:
//   - error: [ipc.ErrFull] for a gofi with too many connections, [ipc.ErrNotRunning] for one that is
//     not running or hung up as it stopped, or nil for any other end.
func unreachable(err error) error {
	switch {
	case errors.Is(err, ipc.ErrFull):
		return ipc.ErrFull
	case errors.Is(err, ipc.ErrNotRunning), errors.Is(err, ipc.ErrClosed):
		return ipc.ErrNotRunning
	default:
		return nil
	}
}

// feed sends the state of a client that subscribed for every change, until ctx ends or a send
// fails.
//
// A change of position alone is sent at most once a second. The last one held back is sent once its
// second is up, so a seek while paused still arrives.
//
// Parameters:
//   - ctx: cancellation for the stream.
//   - send: sends one state.
//
// Returns:
//   - error: the subscribe or send failure, or nil once the states end.
func (d Deps) feed(ctx context.Context, send func(note *Status) error) error {
	states, err := d.Ctrl.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}

	var filter stateFilter

	timer := time.NewTimer(positionInterval)
	defer timer.Stop()

	for {
		// due fires when the state held back is to be sent, and never while none is held.
		var due <-chan time.Time

		if wait, holding := filter.wait(time.Now()); holding {
			timer.Reset(wait)

			due = timer.C
		}

		var next Status

		select {
		case st, open := <-states:
			if !open {
				return nil
			}

			var ok bool

			next, ok = filter.next(&st, time.Now())
			if !ok {
				continue
			}
		case now := <-due:
			next = filter.release(now)
		}

		err = send(&next)
		if err != nil {
			return err
		}
	}
}

// next returns the wire form of st and whether to send it, which a change of position alone within
// a second of the last state sent is not.
//
// Such a change is held back, in place of any held before it, until the filter releases it. A state
// next returns as sent is the one the following calls compare with.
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
		f.held, f.holding = next, true

		return Status{}, false
	}

	f.last, f.sentAt, f.sent, f.holding = next, now, true, false

	return next, true
}

// release returns the change of position alone held back, as sent at now.
//
// Parameters:
//   - now: the time it is sent.
//
// Returns:
//   - Status: the wire form of the state held back.
func (f *stateFilter) release(now time.Time) Status {
	f.last, f.sentAt, f.holding = f.held, now, false

	return f.held
}

// wait returns how long until the change of position alone held back is due, which is a second
// after the last state sent.
//
// Parameters:
//   - now: the time now.
//
// Returns:
//   - [time.Duration]: the time left, or 0 when it is due.
//   - bool: whether a change is held back.
func (f *stateFilter) wait(now time.Time) (time.Duration, bool) {
	if !f.holding {
		return 0, false
	}

	return max(positionInterval-now.Sub(f.sentAt), 0), true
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
	return steadyOf(a) == steadyOf(b)
}

// steadyOf returns the part of a state that a change of position alone leaves as it is.
//
// Parameters:
//   - st: the state.
//
// Returns:
//   - steadyStatus: the part.
func steadyOf(st *Status) steadyStatus {
	return steadyStatus{
		status: st.Status, repeat: st.Repeat, err: st.Error, title: st.StreamTitle, art: st.StreamArt,
		current: st.Current, queue: st.QueueVersion, duration: st.DurationMs, volume: st.Volume, shuffle: st.Shuffle,
		loading: st.Loading,
	}
}
