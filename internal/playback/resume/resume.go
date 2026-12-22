// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// saver saves the states of a subscription, holding back saves of the position alone. While the
// queue is unchanged, it writes the player state without the queue.
type saver struct {
	// lastSaved is when a state was last saved.
	lastSaved time.Time
	// db is the store to write.
	db *store.Store
	// saved is the player state the last whole save wrote, without its queue, which a save of the
	// player state alone updates.
	saved queue.Saved
	// last is the latest state received.
	last playback.State
	// interval is the least time between saves of the position alone.
	interval time.Duration
	// queueVersion is the version of the queue the last whole save wrote.
	queueVersion uint64
	// have reports whether any state was received.
	have bool
	// stored reports whether saved holds a whole save that succeeded.
	stored bool
}

const (
	// defaultInterval is how often the position is saved while playing.
	defaultInterval = 5 * time.Second
	// finalSaveTimeout bounds the save made after the context is canceled.
	finalSaveTimeout = 2 * time.Second
)

// Restore loads the saved queue into the controller, stopped, with the current entry at its saved
// position for play to resume from.
//
// Parameters:
//   - ctx: cancellation for the load and the restore.
//   - ctrl: the controller to restore into.
//   - db: the store with the saved queue.
//
// Returns:
//   - error: the load or restore failure.
func Restore(ctx context.Context, ctrl *playback.Controller, db *store.Store) error {
	saved, err := load(ctx, db)
	if err != nil {
		return fmt.Errorf("load queue: %w", err)
	}

	err = ctrl.Restore(ctx, &saved)
	if err != nil {
		return fmt.Errorf("restore queue: %w", err)
	}

	return nil
}

// Follow saves the queue as it changes until ctx is canceled, and once more then.
//
// Changes to the queue, the current entry, or the transport are saved at once. The position is
// saved at most every 5 seconds while playing. Follow logs why the saves stopped if they failed.
//
// Parameters:
//   - ctx: cancellation for the saver.
//   - sub: the playback controller, whose queue is saved.
//   - db: the store with the saved queue.
//   - log: the logger for save failures.
func Follow(ctx context.Context, sub playback.Subscriber, db *store.Store, log *zerolog.Logger) {
	err := run(ctx, sub, db, defaultInterval)
	if err != nil {
		log.Error().Err(err).Msg("could not save the queue")
	}
}

// run saves the controller's state until ctx is canceled and then saves once more. Changes to the
// queue, the current entry, or the transport are saved at once. The position is saved at most once
// per interval while playing.
//
// Parameters:
//   - ctx: the lifetime of the saves.
//   - sub: the snapshots.
//   - db: the database.
//   - interval: the least time between two saves of the position.
//
// Returns:
//   - error: the failure to subscribe or to save.
func run(ctx context.Context, sub playback.Subscriber, db *store.Store, interval time.Duration) error {
	states, err := sub.Subscribe(ctx)
	if err != nil {
		if ctx.Err() == nil {
			return fmt.Errorf("subscribe: %w", err)
		}

		// The run was canceled before it subscribed, so it still saves the current state once while
		// the controller runs to tell it.
		return saveCurrent(ctx, sub, db)
	}

	follower := saver{
		last: playback.State{},
		saved: queue.Saved{
			Items: nil, Order: nil, Current: -1, Position: 0, Volume: 0, Repeat: queue.RepeatOff, Shuffle: false,
		},
		lastSaved:    time.Time{},
		db:           db,
		interval:     interval,
		have:         false,
		stored:       false,
		queueVersion: 0,
	}

	err = follower.follow(ctx, states)
	if err != nil {
		return err
	}

	if !follower.have {
		return nil
	}

	// The subscription closes when the context is canceled. The last save needs a deadline of its
	// own.
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalSaveTimeout)
	defer cancel()

	saved := follower.last.Saved()

	return saveQueue(final, db, &saved)
}

// follow saves each state from states until the subscription closes. Changes other than the
// position are saved at once, and the position at most once per interval. States that arrive after
// ctx is canceled are only remembered.
//
// Parameters:
//   - ctx: cancellation for the saves.
//   - states: the controller's state subscription.
//
// Returns:
//   - error: a save that failed before ctx was canceled.
func (s *saver) follow(ctx context.Context, states <-chan playback.State) error {
	for state := range states {
		// After cancellation the final save writes the latest state.
		if ctx.Err() != nil {
			s.last, s.have = state, true

			continue
		}

		if s.have && !changed(&s.last, &state) && time.Since(s.lastSaved) < s.interval {
			s.last = state

			continue
		}

		err := s.save(ctx, &state)
		if err != nil && ctx.Err() == nil {
			return err
		}

		// A save cut short by cancellation is repeated by the final save.
		s.last, s.lastSaved, s.have = state, time.Now(), true
	}

	return nil
}

// save writes the player state alone when the queue is the one the last whole save wrote, and
// everything otherwise.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - state: the state to save.
//
// Returns:
//   - error: the write failure.
func (s *saver) save(ctx context.Context, state *playback.State) error {
	if s.stored && state.QueueVersion == s.queueVersion {
		s.saved.Current = addedIndex(state)
		s.saved.Position, s.saved.Volume = state.Position, state.Volume
		s.saved.Repeat, s.saved.Shuffle = state.Repeat, state.Shuffle

		return savePlayer(ctx, s.db, &s.saved)
	}

	saved := state.Saved()

	s.stored = false

	err := saveQueue(ctx, s.db, &saved)
	if err != nil {
		return err
	}

	// A save of the player state alone does not write the queue, so it need not be kept.
	saved.Items, saved.Order = nil, nil
	s.saved, s.queueVersion, s.stored = saved, state.QueueVersion, true

	return nil
}

// addedIndex returns where the current entry of state was added to the queue. Entry IDs grow in the
// order entries are added, so the index is the count of entries with a smaller ID.
//
// Parameters:
//   - state: the state.
//
// Returns:
//   - int: the index, or -1 when no entry is current.
func addedIndex(state *playback.State) int {
	index, found := 0, false

	for i := range state.Queue {
		switch id := state.Queue[i].ID; {
		case id < state.Current:
			index++
		case id == state.Current:
			found = true
		default:
		}
	}

	if !found {
		return -1
	}

	return index
}

// saveCurrent saves the controller's current state with a deadline of its own, for use after ctx is
// canceled.
//
// It reads the state as the first snapshot of a subscription of its own, which is the current one.
// A controller that has already stopped no longer tells its state. Its queue is then the one
// restored at startup, so nothing is lost.
//
// Parameters:
//   - ctx: the context, which may have ended already.
//   - sub: the snapshots.
//   - db: the database.
//
// Returns:
//   - error: the failure to read the state or to save it.
func saveCurrent(ctx context.Context, sub playback.Subscriber, db *store.Store) error {
	final, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalSaveTimeout)
	defer cancel()

	states, err := sub.Subscribe(final)

	switch {
	case errors.Is(err, playback.ErrClosed):
		return nil
	case err != nil:
		return fmt.Errorf("read state: %w", err)
	default:
	}

	state, ok := <-states
	if !ok {
		return nil
	}

	saved := state.Saved()

	return saveQueue(final, db, &saved)
}

// changed reports whether anything other than the position differs, which the queue does when its
// version does.
//
// Parameters:
//   - a: the state before.
//   - b: the state after.
//
// Returns:
//   - bool: whether they differ.
func changed(a, b *playback.State) bool {
	return a.Current != b.Current || a.Status != b.Status || a.Volume != b.Volume ||
		a.Repeat != b.Repeat || a.Shuffle != b.Shuffle || a.QueueVersion != b.QueueVersion
}
