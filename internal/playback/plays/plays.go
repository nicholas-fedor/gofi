// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plays

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Step is what one snapshot shows of the entry playing, measured against the snapshot before.
type Step struct {
	// Prev is the snapshot before, or the zero Snapshot for the first.
	Prev Snapshot
	// Now is this snapshot.
	Now Snapshot
	// Moved is how far the position moved forward since the snapshot before, within the same entry.
	// It counts only a move that is no seek, one no further than the time between the snapshots
	// allows, and is 0 otherwise.
	Moved time.Duration
	// Since is the time since the snapshot before, or 0 for the first.
	Since time.Duration
}

// Snapshot is what a play rule needs of one playback snapshot.
type Snapshot struct {
	// StreamTitle is the title a live stream has on air, or "".
	StreamTitle string
	// Item is the current entry's item, or the zero Item when none is current.
	Item queue.Item
	// Entry is the current entry's ID, or 0.
	Entry uint64
	// Revision is the revision of the source that gave the stream being heard.
	Revision int64
	// Position is the position in the current entry.
	Position time.Duration
	// Length is the current entry's length by the decoder, or by the item while the decoder does
	// not know it yet. It is 0 when neither does.
	Length time.Duration
	// Index is the current entry's index in the queue, or -1.
	Index int
	// Heard reports whether the entry was playing and opened.
	Heard bool
	// Reconnecting reports whether a live stream redials a dropped connection.
	Reconnecting bool
	// Stopped reports whether playback stopped.
	Stopped bool
}

// Observer turns playback snapshots into steps.
type Observer struct {
	// seen is when the last snapshot came.
	seen time.Time
	// last is the last snapshot.
	last Snapshot
	// have reports whether a snapshot came.
	have bool
}

// seekTolerance is how far the position may move beyond the time between two snapshots before
// the move is a seek.
const seekTolerance = time.Second

// Observe follows one snapshot.
//
// Parameters:
//   - st: the snapshot.
//   - now: when it came.
//
// Returns:
//   - Step: the snapshot, measured against the one before.
func (o *Observer) Observe(st *playback.State, now time.Time) Step {
	snap := snapshotOf(st)
	step := Step{Prev: o.last, Now: snap, Moved: 0, Since: 0}

	if o.have {
		step.Since = now.Sub(o.seen)

		moved := snap.Position - o.last.Position
		if snap.Entry == o.last.Entry && moved > 0 && moved <= step.Since+seekTolerance {
			step.Moved = moved
		}
	}

	o.seen, o.last, o.have = now, snap, true

	return step
}

// Audible reports whether the snapshot played the entry's own audio. It was then heard and was not
// redialing a dropped stream, which plays silence.
//
// Returns:
//   - bool: whether the entry's audio played.
func (s *Snapshot) Audible() bool {
	return s.Heard && !s.Reconnecting
}

// snapshotOf returns what a play rule needs of a playback snapshot.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - Snapshot: the snapshot.
func snapshotOf(st *playback.State) Snapshot {
	snap := Snapshot{
		Item: queue.Item{}, StreamTitle: st.StreamTitle, Entry: st.Current, Revision: st.Revision,
		Position: st.Position, Length: 0, Index: st.Index(), Heard: st.Heard(), Reconnecting: st.Reconnecting,
		Stopped: st.Status == playback.StatusStopped,
	}

	if snap.Index >= 0 {
		snap.Item = st.Queue[snap.Index].Item
		snap.Length = lengthOf(st, &snap.Item)
	}

	return snap
}

// lengthOf returns the length of the current entry by the decoder, or by the item when the decoder
// does not know it yet.
//
// Parameters:
//   - st: the snapshot.
//   - item: the current entry's item.
//
// Returns:
//   - [time.Duration]: the length, or 0 when neither knows it.
func lengthOf(st *playback.State, item *queue.Item) time.Duration {
	if st.Duration > 0 {
		return st.Duration
	}

	return item.Duration
}
