// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// playItems replaces the queue with items, plays the one at start, and waits until the entry
// opens or nothing does, as playOutcome does, so the client hears of a play that failed.
//
// Parameters:
//   - ctx: cancellation for the call and the wait.
//   - items: the items to queue.
//   - start: the index of the item to play first.
//
// Returns:
//   - error: the controller failure, or the failures of the entries that would not open when
//     none did.
func (s *Server) playItems(ctx context.Context, items []playback.Item, start int) error {
	_, err := s.playOutcome(ctx, items, start)

	return err
}

// playOutcome replaces the queue with items, plays the one at start, and waits until the entry
// opens or nothing does. The controller answers once the open starts and shows how it ended in
// its state, so the wait follows the state, bounded by ctx.
//
// Parameters:
//   - ctx: cancellation for the call and the wait.
//   - items: the items to queue.
//   - start: the index of the item to play first.
//
// Returns:
//   - playback.State: the state the open ended in, which shows where the entry opened.
//   - error: the controller failure, or the failures of the entries that would not open when
//     none did.
func (s *Server) playOutcome(ctx context.Context, items []playback.Item, start int) (playback.State, error) {
	watch, cancel := context.WithCancel(ctx)
	defer cancel()

	// Subscribing first leaves no snapshot of the outcome unseen.
	states, err := s.ctrl.Subscribe(watch)
	if err != nil {
		return playback.State{}, failed("play", err)
	}

	err = s.ctrl.Play(ctx, items, start)
	if err != nil {
		return playback.State{}, failed("play", err)
	}

	// The controller runs commands in order, so this state follows the play.
	after, err := s.ctrl.State(ctx)
	if err != nil {
		return playback.State{}, failed("play", err)
	}

	st, err := awaitOpen(ctx, states, &after)
	if err != nil {
		return playback.State{}, failed("play", err)
	}

	return st, nil
}

// awaitOpen waits until the play that after follows has opened an entry or given up. Snapshots
// from before the play are skipped. The wait ends once the state no longer shows an entry of the
// play's queue opening, which also covers another command playing something else meanwhile.
//
// Parameters:
//   - ctx: bounds the wait.
//   - states: the controller's snapshots.
//   - after: the state just after the play.
//
// Returns:
//   - playback.State: the state the wait ended on.
//   - error: the failures in the state when playback stopped on an entry of the play's queue
//     with nothing open, [playback.ErrClosed] when the controller stopped, or ctx's error.
func awaitOpen(ctx context.Context, states <-chan playback.State, after *playback.State) (playback.State, error) {
	queued := make(map[uint64]bool, len(after.Queue))
	for i := range after.Queue {
		queued[after.Queue[i].ID] = true
	}

	st := *after

	for {
		done, err := outcome(&st, queued)
		if done {
			return st, err
		}

		select {
		case <-ctx.Done():
			return playback.State{}, fmt.Errorf("wait for the open: %w", ctx.Err())
		case next, open := <-states:
			if !open {
				return playback.State{}, playback.ErrClosed
			}

			if next.Version > after.Version {
				st = next
			}
		}
	}
}

// outcome reports whether a state shows the open of a play ended, and how.
//
// Parameters:
//   - st: the state.
//   - queued: the entries of the play's queue.
//
// Returns:
//   - bool: whether the open ended: the state no longer shows an entry of the play's queue
//     opening.
//   - error: the failures in the state when playback stopped on an entry of the play's queue,
//     or nil.
func outcome(st *playback.State, queued map[uint64]bool) (bool, error) {
	switch {
	case st.Loading && queued[st.Current]:
		return false, nil
	case st.Status == playback.StatusStopped && st.Err != nil && queued[st.Current]:
		return true, st.Err
	default:
		return true, nil
	}
}
