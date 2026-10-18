// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import "context"

// Keeper keeps the history for the commands that reach the running gofi and for the follower
// of the plays, through the same log the running gofi lists the plays from, and calls changed
// after every play it records and after a clear, so what lists the plays can list them again.
// The reads pass through as they are.
type Keeper struct {
	// Log keeps the plays and answers the reads.
	*Log

	// changed hears of every change that went through.
	changed func()
}

// The keeper records the plays the follower hears.
var _ Recorder = Keeper{Log: nil, changed: nil}

// NewKeeper returns a keeper of the plays log keeps.
//
// Parameters:
//   - log: the log.
//   - changed: hears of every change that went through.
//
// Returns:
//   - Keeper: the keeper.
func NewKeeper(log *Log, changed func()) Keeper {
	return Keeper{Log: log, changed: changed}
}

// Clear deletes every play and tells of the change.
//
// Parameters:
//   - ctx: bounds the write.
//
// Returns:
//   - int: how many plays there were.
//   - error: the write failure.
func (k Keeper) Clear(ctx context.Context) (int, error) {
	cleared, err := k.Log.Clear(ctx)

	return cleared, k.told(err)
}

// Record keeps a play and tells of the change.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - heard: the play.
//
// Returns:
//   - error: the lookup or write failure.
func (k Keeper) Record(ctx context.Context, heard *Heard) error {
	return k.told(k.Log.Record(ctx, heard))
}

// told tells of a change to the history that went through.
//
// Parameters:
//   - err: the change's failure, or nil.
//
// Returns:
//   - error: err, as the log returned it.
func (k Keeper) told(err error) error {
	if err == nil {
		k.changed()
	}

	return err
}
