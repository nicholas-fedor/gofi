// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestQueue returns an empty queue with a fixed random seed.
func newTestQueue() *queue {
	return newQueue(rand.New(rand.NewPCG(7, 7)))
}

// queueRefs returns the refs of the queue entries in play order.
func queueRefs(q *queue) []string {
	entries := q.ordered()
	out := make([]string, 0, len(entries))

	for _, e := range entries {
		out = append(out, e.Item.Ref)
	}

	return out
}

// TestQueueReplace covers that replace swaps the queue contents, never reuses entry IDs, and
// returns zero for an out-of-range start or no items.
func TestQueueReplace(t *testing.T) {
	t.Parallel()

	q := newTestQueue()

	first := q.replace(items("a", "b"), 1)
	assert.Equal(t, []string{"a", "b"}, queueRefs(q))

	second := q.replace(items("c"), 0)
	assert.Equal(t, []string{"c"}, queueRefs(q))
	assert.NotEqual(t, first, second, "entry IDs are never reused")

	assert.Zero(t, q.replace(items("d"), 5), "out of range start")
	assert.Zero(t, q.replace(nil, 0))
}

// TestQueueFollowingAndPreceding covers the next and previous entry for each repeat mode, for
// auto advance and manual skips, and for unknown IDs and an empty queue.
func TestQueueFollowingAndPreceding(t *testing.T) {
	t.Parallel()

	q := newTestQueue()
	ids := q.add(items("a", "b", "c"))

	// tests lists the start entry, repeat mode and advance kind for following, and the entry
	// each should yield.
	tests := []struct {
		name   string
		from   uint64
		repeat Repeat
		auto   bool
		want   uint64
	}{
		{name: "start", from: 0, want: ids[0]},
		{name: "middle", from: ids[0], want: ids[1]},
		{name: "end", from: ids[2], want: 0},
		{name: "end with repeat all", from: ids[2], repeat: RepeatAll, want: ids[0]},
		{name: "repeat one auto", from: ids[1], repeat: RepeatOne, auto: true, want: ids[1]},
		{name: "repeat one manual", from: ids[1], repeat: RepeatOne, want: ids[2]},
		{name: "repeat one manual wraps", from: ids[2], repeat: RepeatOne, want: ids[0]},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, q.following(tt.from, tt.repeat, tt.auto), tt.name)
	}

	assert.Equal(t, ids[0], q.preceding(ids[1], RepeatOff))
	assert.Zero(t, q.preceding(ids[0], RepeatOff))
	assert.Equal(t, ids[2], q.preceding(ids[0], RepeatAll))
	assert.Zero(t, q.preceding(999, RepeatAll))
	assert.Zero(t, newTestQueue().following(0, RepeatAll, false))
}

// TestQueueShuffleKeepsEveryEntry covers that shuffling puts the current entry first and keeps
// every entry, that added entries play last, that remove reports unknown IDs, and that
// unshuffling restores the added order.
func TestQueueShuffleKeepsEveryEntry(t *testing.T) {
	t.Parallel()

	q := newTestQueue()
	ids := q.add(items("a", "b", "c", "d"))

	q.setShuffle(true, ids[2])
	assert.Equal(t, "c", queueRefs(q)[0])
	assert.ElementsMatch(t, []string{"a", "b", "c", "d"}, queueRefs(q))

	q.add(items("e", "f"))
	assert.ElementsMatch(t, []string{"e", "f"}, queueRefs(q)[4:], "added entries play last")

	require.True(t, q.remove(ids[0]))
	require.False(t, q.remove(ids[0]))
	assert.ElementsMatch(t, []string{"b", "c", "d", "e", "f"}, queueRefs(q))

	q.setShuffle(false, 0)
	assert.Equal(t, []string{"b", "c", "d", "e", "f"}, queueRefs(q))
}
