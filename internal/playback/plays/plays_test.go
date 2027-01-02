// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plays

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// stateAt returns a playing snapshot of the entry with id at a position.
//
// Parameters:
//   - id: the entry, or 0 for none.
//   - pos: the position.
//
// Returns:
//   - playback.State: the snapshot.
func stateAt(id uint64, pos time.Duration) playback.State {
	st := playback.State{Status: playback.StatusPlaying, Current: id, Position: pos}

	if id != 0 {
		st.Queue = []queue.Entry{{ID: id, Item: queue.Item{Track: catalog.Track{Ref: "a", Duration: time.Minute}}}}
	}

	return st
}

// TestObserve covers the steps of a play:
//   - the first snapshot moves nothing.
//   - the position's move within the time between snapshots is heard.
//   - a move further than it, a move back, and a move into another entry are seeks.
//   - the snapshot before comes with each step.
func TestObserve(t *testing.T) {
	t.Parallel()

	var obs Observer

	start := time.Unix(1000, 0)

	opening := stateAt(1, 0)
	opening.Revision = 3

	first := obs.Observe(&opening, start)
	assert.Equal(t, int64(3), first.Now.Revision)
	assert.Zero(t, first.Moved)
	assert.Zero(t, first.Since)
	assert.Equal(t, uint64(1), first.Now.Entry)
	assert.Equal(t, time.Minute, first.Now.Length, "the item's length while the decoder does not know it")

	played := obs.Observe(new(stateAt(1, time.Second)), start.Add(time.Second))
	assert.Equal(t, time.Second, played.Moved)
	assert.Equal(t, time.Second, played.Since)
	assert.Equal(t, uint64(1), played.Prev.Entry)

	late := obs.Observe(new(stateAt(1, 2400*time.Millisecond)), start.Add(1500*time.Millisecond))
	assert.Equal(t, 1400*time.Millisecond, late.Moved, "a move within the tolerance is heard")

	seek := obs.Observe(new(stateAt(1, 30*time.Second)), start.Add(2*time.Second))
	assert.Zero(t, seek.Moved, "a move further than the time between snapshots is a seek")

	back := obs.Observe(new(stateAt(1, 10*time.Second)), start.Add(3*time.Second))
	assert.Zero(t, back.Moved, "a move back is a seek")

	other := obs.Observe(new(stateAt(2, 11*time.Second)), start.Add(4*time.Second))
	assert.Zero(t, other.Moved, "a move into another entry is no play of either")

	none := obs.Observe(new(stateAt(0, 0)), start.Add(5*time.Second))
	assert.Equal(t, -1, none.Now.Index)
	assert.Zero(t, none.Now.Length)
}

// TestSnapshotAudible covers the entry's own audio playing only while it is heard and not
// redialing.
func TestSnapshotAudible(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		snap Snapshot
		want bool
	}{
		{name: "heard", snap: Snapshot{Heard: true}, want: true},
		{name: "redialing", snap: Snapshot{Heard: true, Reconnecting: true}, want: false},
		{name: "not heard", snap: Snapshot{}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, tc.snap.Audible())
		})
	}
}

// TestLengthOf covers the decoder's length being used in place of the item's, and the item's being
// used while the decoder's is unknown.
func TestLengthOf(t *testing.T) {
	t.Parallel()

	item := queue.Item{Duration: time.Minute}

	assert.Equal(t, time.Minute, lengthOf(&playback.State{}, &item))
	assert.Equal(t, 2*time.Minute, lengthOf(&playback.State{Duration: 2 * time.Minute}, &item))
}
