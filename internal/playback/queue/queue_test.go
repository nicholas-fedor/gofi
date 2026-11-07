// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// newTestQueue returns an empty queue with a fixed random seed.
func newTestQueue() *Queue {
	return New(rand.New(rand.NewPCG(7, 7)))
}

// queueRefs returns the refs of the queue entries in play order.
func queueRefs(q *Queue) []string {
	entries := q.Ordered()
	out := make([]string, 0, len(entries))

	for _, e := range entries {
		out = append(out, e.Item.Ref)
	}

	return out
}

// items returns queue items from the test source for the given refs.
func items(refs ...string) []Item {
	out := make([]Item, 0, len(refs))
	for _, ref := range refs {
		out = append(out, Item{Source: "test", Ref: ref, Title: ref})
	}

	return out
}

// onAlbum returns a queue item of the test source on an album, with gain data.
//
// Parameters:
//   - ref: the item's ref.
//   - album: the album's ref, or "" for none.
//   - gain: the gain data.
//
// Returns:
//   - Item: the item.
func onAlbum(ref, album string, gain audio.Gain) Item {
	return Item{Source: "test", Ref: ref, Title: ref, AlbumRef: album, Gain: gain}
}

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

// TestQueueFollowingAndPreceding covers the next and previous entry for each repeat mode, for
// auto advance and for manual skips. It also covers unknown IDs and an empty queue.
func TestQueueFollowingAndPreceding(t *testing.T) {
	t.Parallel()

	q := newTestQueue()
	ids := q.Add(items("a", "b", "c"))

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
		assert.Equal(t, tt.want, q.Following(tt.from, tt.repeat, tt.auto), tt.name)
	}

	assert.Equal(t, ids[0], q.Preceding(ids[1], RepeatOff))
	assert.Zero(t, q.Preceding(ids[0], RepeatOff))
	assert.Equal(t, ids[2], q.Preceding(ids[0], RepeatAll))
	assert.Zero(t, q.Preceding(999, RepeatAll))
	assert.Zero(t, newTestQueue().Following(0, RepeatAll, false))
}

// TestQueueShuffleKeepsEveryEntry covers that:
//   - shuffling puts the current entry first and keeps every entry.
//   - added entries play last.
//   - remove reports unknown IDs.
//   - unshuffling restores the added order.
func TestQueueShuffleKeepsEveryEntry(t *testing.T) {
	t.Parallel()

	q := newTestQueue()
	ids := q.Add(items("a", "b", "c", "d"))

	q.SetShuffle(true, ids[2])
	assert.Equal(t, "c", queueRefs(q)[0])
	assert.ElementsMatch(t, []string{"a", "b", "c", "d"}, queueRefs(q))

	q.Add(items("e", "f"))
	assert.ElementsMatch(t, []string{"e", "f"}, queueRefs(q)[4:], "added entries play last")

	require.True(t, q.Remove(ids[0]))
	require.False(t, q.Remove(ids[0]))
	assert.ElementsMatch(t, []string{"b", "c", "d", "e", "f"}, queueRefs(q))

	q.SetShuffle(false, 0)
	assert.Equal(t, []string{"b", "c", "d", "e", "f"}, queueRefs(q))
}

// TestQueueMove covers moving an entry up and down the play order. The entry stops at both ends,
// even for offsets that would overflow. An unknown ID is reported.
func TestQueueMove(t *testing.T) {
	t.Parallel()

	// tests lists the entry to move by its added index, the offset, and the play order after.
	tests := []struct {
		name   string
		want   []string
		entry  int
		offset int
	}{
		{name: "down", entry: 1, offset: 2, want: []string{"a", "c", "d", "b", "e"}},
		{name: "up", entry: 3, offset: -2, want: []string{"a", "d", "b", "c", "e"}},
		{name: "zero", entry: 2, offset: 0, want: []string{"a", "b", "c", "d", "e"}},
		{name: "past the end", entry: 1, offset: 10, want: []string{"a", "c", "d", "e", "b"}},
		{name: "past the start", entry: 3, offset: -10, want: []string{"d", "a", "b", "c", "e"}},
		{name: "last stays last", entry: 4, offset: 1, want: []string{"a", "b", "c", "d", "e"}},
		{name: "huge offset", entry: 0, offset: math.MaxInt, want: []string{"b", "c", "d", "e", "a"}},
		{name: "huge negative offset", entry: 4, offset: math.MinInt, want: []string{"e", "a", "b", "c", "d"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			q := newTestQueue()
			ids := q.Add(items("a", "b", "c", "d", "e"))

			require.True(t, q.Move(ids[tt.entry], tt.offset))
			assert.Equal(t, tt.want, queueRefs(q))
		})
	}

	t.Run("unknown", func(t *testing.T) {
		t.Parallel()

		q := newTestQueue()
		q.Add(items("a", "b"))

		assert.False(t, q.Move(999, 1))
		assert.Equal(t, []string{"a", "b"}, queueRefs(q))
	})
}

// TestQueueKeep covers that keep leaves only the given entry with its ID. Later entries play
// after it with new IDs. For an entry that is not queued, keep empties the queue.
func TestQueueKeep(t *testing.T) {
	t.Parallel()

	q := newTestQueue()
	ids := q.Add(items("a", "b", "c"))
	q.SetShuffle(true, ids[0])

	q.Keep(ids[1])
	assert.Equal(t, []string{"b"}, queueRefs(q))

	entry, ok := q.Entry(ids[1])
	require.True(t, ok)
	assert.Equal(t, ids[1], entry.ID, "the kept entry keeps its ID")

	added := q.Add(items("d"))
	assert.Equal(t, []string{"b", "d"}, queueRefs(q), "entries added after keep play after it")
	assert.Greater(t, added[0], ids[2], "entry IDs are never reused")

	q.Keep(0)
	assert.Empty(t, queueRefs(q))
}

// TestQueueRemoveSource covers removing one source's entries from a shuffled queue. The other
// entries keep their play order, and the entry kept stays even though it is the source's. A
// source with no entries changes nothing.
func TestQueueRemoveSource(t *testing.T) {
	t.Parallel()

	q := newTestQueue()
	added := items("a", "b", "c", "d", "e", "f")
	added[1].Source, added[3].Source, added[4].Source = "gone", "gone", "gone"
	ids := q.Add(added)
	q.SetShuffle(true, ids[0])

	want := slices.DeleteFunc(queueRefs(q), func(ref string) bool { return ref == "b" || ref == "e" })
	version := q.Version

	q.RemoveSource("gone", ids[3])
	assert.Equal(t, want, queueRefs(q))
	assert.NotEqual(t, version, q.Version, "the queue changed")

	version = q.Version

	q.RemoveSource("none", 0)
	assert.Equal(t, want, queueRefs(q))
	assert.Equal(t, version, q.Version, "nothing changed")
}

// TestQueueShuffleAfter covers that shuffling the play order after an entry keeps the entries up
// to and including that one in place. It keeps the rest as a set in a new order and leaves the
// shuffle mode alone. For no entry, it shuffles everything.
func TestQueueShuffleAfter(t *testing.T) {
	t.Parallel()

	added := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}

	q := newTestQueue()
	ids := q.Add(items(added...))

	q.ShuffleAfter(ids[3])

	got := queueRefs(q)
	assert.Equal(t, added[:4], got[:4], "played and current keep their places")
	assert.ElementsMatch(t, added[4:], got[4:])
	assert.NotEqual(t, added[4:], got[4:], "the up next order changes")
	assert.False(t, q.Shuffle, "the shuffle mode is unchanged")

	q.ShuffleAfter(0)

	all := queueRefs(q)
	assert.ElementsMatch(t, added, all)
	assert.NotEqual(t, got, all, "with no current entry everything is shuffled")

	last := q.Ordered()[len(added)-1].ID
	q.ShuffleAfter(last)
	assert.Equal(t, all, queueRefs(q), "nothing follows the last entry")
}

// TestQueueSetShuffleUnchanged covers that setting the shuffle mode it already has keeps the
// play order, so a moved or reshuffled order survives a redundant call.
func TestQueueSetShuffleUnchanged(t *testing.T) {
	t.Parallel()

	q := newTestQueue()
	ids := q.Add(items("a", "b", "c", "d"))

	require.True(t, q.Move(ids[3], -3))
	q.SetShuffle(false, ids[0])
	assert.Equal(t, []string{"d", "a", "b", "c"}, queueRefs(q), "turning shuffle off again keeps moves")

	q.SetShuffle(true, ids[0])
	shuffled := queueRefs(q)

	q.SetShuffle(true, ids[0])
	assert.Equal(t, shuffled, queueRefs(q), "turning shuffle on again keeps the order")
}

// TestQueueOrderedShared covers the play order being built once per change and shared until the
// next. Every change gives a new slice and a new version. A slice handed out earlier keeps what
// it held, and an append to it cannot write into the queue's.
func TestQueueOrderedShared(t *testing.T) {
	t.Parallel()

	q := newTestQueue()
	ids := q.Add(items("a", "b", "c"))

	first, version := q.Ordered(), q.Version
	assert.Same(t, &first[0], &q.Ordered()[0], "an unchanged queue shares its play order")
	assert.Equal(t, version, q.Version)
	assert.Equal(t, len(first), cap(first))

	// changes lists each kind of change to the entries or the play order.
	changes := map[string]func(){
		"add":          func() { q.Add(items("d")) },
		"move":         func() { q.Move(ids[0], 1) },
		"remove":       func() { q.Remove(ids[1]) },
		"shuffle":      func() { q.SetShuffle(true, ids[0]) },
		"shuffleAfter": func() { q.ShuffleAfter(0) },
		"replace":      func() { q.Replace(items("e", "f"), 0) },
		"restore":      func() { q.Restore(items("g", "h"), []int{1, 0}, false) },
		"keep":         func() { q.Keep(q.Ordered()[0].ID) },
	}

	for _, name := range []string{"add", "move", "remove", "shuffle", "shuffleAfter", "replace", "restore", "keep"} {
		before, was := q.Ordered(), q.Version
		held := append([]Entry(nil), before...)

		changes[name]()

		after := q.Ordered()
		assert.NotEqual(t, was, q.Version, name)
		assert.Equal(t, held, before, "%s left an earlier play order as it was", name)

		if len(before) > 0 && len(after) > 0 {
			assert.NotSame(t, &before[0], &after[0], "%s builds a new play order", name)
		}
	}

	appended := append(q.Ordered(), Entry{ID: 99, Item: Item{Ref: "z"}})
	assert.NotSame(t, &appended[0], &q.Ordered()[0], "an append copies the shared play order")
}

// TestBesideAlbum covers the auto mode's album test. An entry plays beside its album when the
// entry before or after it in the play order is on the same album. Albums match by album ref
// within one source, or by album title for entries queued without a ref. Entries without an
// album, entries of another source, and entries the play order moved apart are not.
func TestBesideAlbum(t *testing.T) {
	t.Parallel()

	q := New(rand.New(rand.NewPCG(1, 2)))
	q.Add([]Item{
		onAlbum("a1", "A", audio.Gain{}), onAlbum("a2", "A", audio.Gain{}), onAlbum("b1", "B", audio.Gain{}),
		{Source: "other", Ref: "x1", AlbumRef: "B"},
		{Source: "test", Ref: "t1", Album: "Mezzanine"},
		{Source: "test", Ref: "t2", Album: "Mezzanine"},
		{Source: "test", Ref: "n1"},
		{Source: "test", Ref: "n2"},
	})

	got := map[string]bool{}
	for _, entry := range q.Ordered() {
		got[entry.Item.Ref] = q.BesideAlbum(entry.ID)
	}

	assert.Equal(t, map[string]bool{
		"a1": true, "a2": true, "b1": false, "x1": false, "t1": true, "t2": true, "n1": false, "n2": false,
	}, got)

	require.True(t, q.Move(2, 2), "a2 moves after b1")
	assert.False(t, q.BesideAlbum(1), "a1 no longer plays beside a2")
	assert.False(t, q.BesideAlbum(99), "an entry that is not queued")
}
