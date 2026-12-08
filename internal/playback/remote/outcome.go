// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Play replaces the queue with items and plays the one at start. It waits until the entry opens
// or nothing does, so the caller hears of a play that failed. The controller returns once the
// open starts, and shows how the open ended only in its state. The wait follows that state until
// the context ends.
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
func (d Deps) Play(ctx context.Context, items []queue.Item, start int) (playback.State, error) {
	watch, cancel := context.WithCancel(ctx)
	defer cancel()

	// Subscribing first leaves no snapshot of the outcome unseen.
	states, err := d.Ctrl.Subscribe(watch)
	if err != nil {
		return playback.State{}, failed("play", err)
	}

	err = d.Ctrl.Play(ctx, items, start)
	if err != nil {
		return playback.State{}, failed("play", err)
	}

	// The controller runs commands in order, so this state follows the play.
	after, err := d.Ctrl.State(ctx)
	if err != nil {
		return playback.State{}, failed("play", err)
	}

	st, err := awaitOpen(ctx, states, &after)
	if err != nil {
		return playback.State{}, failed("play", err)
	}

	return st, nil
}

// playLinks replaces the queue with what the links name and plays it from the track the first
// link names to start at. It waits for the track to open, as [Deps.Play] does.
//
// Parameters:
//   - ctx: cancellation for the call.
//   - params: the links.
//
// Returns:
//   - ipc.None: no result.
//   - error: an invalid params error for no links or links that name nothing to play, the
//     resolve or controller failure, or why nothing opened.
func (d Deps) playLinks(ctx context.Context, params linksParams) (ipc.None, error) {
	if len(params.Links) == 0 {
		return ipc.None{}, &ipc.Error{Message: "no links", Code: ipc.CodeInvalidParams}
	}

	tracks, start, err := d.Links.Links(ctx, params.Links)
	if err != nil {
		return ipc.None{}, fmt.Errorf("read links: %w", err)
	}

	items := queue.OfList(tracks, catalog.Origin{Source: "", Ref: ""})
	if len(items) == 0 {
		return ipc.None{}, &ipc.Error{Message: "the links name nothing to play", Code: ipc.CodeInvalidParams}
	}

	_, err = d.Play(ctx, items, min(max(start, 0), len(items)-1))

	return ipc.None{}, err
}

// awaitOpen waits until the play that after follows has opened an entry or given up. Snapshots
// from before the play are skipped. The wait ends once the state no longer shows an entry of the
// play's queue opening, which also covers another command playing something else meanwhile.
//
// Parameters:
//   - ctx: bounds the wait.
//   - states: the controller's snapshots.
//   - after: the first state read after the play.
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
