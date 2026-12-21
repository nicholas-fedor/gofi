// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestQueueReplace covers that replace swaps the queue contents and never reuses entry IDs. It
// returns zero for an out-of-range start or no items.
func TestQueueReplace(t *testing.T) {
	t.Parallel()

	q := newTestQueue()

	first := q.Replace(items("a", "b"), 1)
	assert.Equal(t, []string{"a", "b"}, queueRefs(q))

	second := q.Replace(items("c"), 0)
	assert.Equal(t, []string{"c"}, queueRefs(q))
	assert.NotEqual(t, first, second, "entry IDs are never reused")

	assert.Zero(t, q.Replace(items("d"), 5), "out of range start")
	assert.Zero(t, q.Replace(nil, 0))
}

// TestQueueAddAfter covers items added to play right after an entry. They keep the order given, in
// either shuffle mode, and the entries after that entry follow them. With no entry queued, such as
// 0, they play first. Entry IDs keep counting up.
func TestQueueAddAfter(t *testing.T) {
	t.Parallel()

	// tests lists the queue, the entry the items follow, and the play order after the add.
	tests := []struct {
		name    string
		after   int
		want    []string
		shuffle bool
	}{
		{name: "after the first entry", after: 0, want: []string{"a", "x", "y", "b", "c"}, shuffle: false},
		{name: "after the last entry", after: 2, want: []string{"a", "b", "c", "x", "y"}, shuffle: false},
		{name: "no entry", after: -1, want: []string{"x", "y", "a", "b", "c"}, shuffle: false},
		{name: "while shuffling", after: 0, want: nil, shuffle: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			q := newTestQueue()
			ids := q.Add(items("a", "b", "c"))
			q.SetShuffle(tt.shuffle, ids[0])

			before := queueRefs(q)

			var after uint64
			if tt.after >= 0 {
				after = ids[tt.after]
			}

			added := q.AddAfter(items("x", "y"), after)
			require.Len(t, added, 2)
			assert.Greater(t, added[0], ids[2], "entry IDs keep counting up")
			assert.Equal(t, added[0]+1, added[1])

			if !tt.shuffle {
				assert.Equal(t, tt.want, queueRefs(q))

				return
			}

			at := 1 + slices.Index(before, "a")
			want := append(append(append([]string{}, before[:at]...), "x", "y"), before[at:]...)
			assert.Equal(t, want, queueRefs(q), "the items play next in the order given")
		})
	}
}
