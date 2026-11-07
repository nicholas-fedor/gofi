// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// skippingOpener is the fake opener of a source that knows some of its items cannot play, as the
// YouTube source knows a removed video.
type skippingOpener struct {
	*fakeOpener

	// gone names the refs known to be unavailable.
	gone map[string]bool
}

// The skipping opener tells the controller which entries to pass over.
var _ Opener = (*skippingOpener)(nil)

// Unavailable reports whether item's ref is known to be unavailable.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - bool: whether gone names its ref.
func (s *skippingOpener) Unavailable(item *queue.Item) bool {
	return s.gone[item.Ref]
}

// newSkippingHarness starts a controller whose opener serves frames and knows the refs gone
// names are unavailable.
//
// Parameters:
//   - t: the test.
//   - frames: the track lengths in frames, by ref.
//   - gone: the refs known to be unavailable.
//
// Returns:
//   - *harness: the harness.
func newSkippingHarness(t *testing.T, frames map[string]int, gone ...string) *harness {
	t.Helper()

	fake := &fakeOpener{frames: frames}
	opener := &skippingOpener{fakeOpener: fake, gone: map[string]bool{}}

	for _, ref := range gone {
		opener.gone[ref] = true
	}

	return newHarnessFor(t, opener, fake)
}

// unavailableRefs returns refs u1 to un, the refs of entries known to be unavailable.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - []string: the refs.
func unavailableRefs(n int) []string {
	refs := make([]string, 0, n)
	for i := range n {
		refs = append(refs, "u"+string(rune('1'+i)))
	}

	return refs
}

// TestUnavailablePassedOver covers the entries the opener knows are unavailable. Playback passes
// over them without opening them and without counting them as failures. The cases are:
//   - after an entry that failed to open.
//   - more of them in a row than the failures that end playback.
//   - on next.
//   - as the entry to follow the playing track.
func TestUnavailablePassedOver(t *testing.T) {
	t.Parallel()

	gone := unavailableRefs(maxFailures + 1)

	t.Run("after a failed open", func(t *testing.T) {
		t.Parallel()

		h := newSkippingHarness(t, map[string]int{"b": 10000}, gone...)
		require.NoError(t, h.c.Play(t.Context(), items(append(append([]string{"missing"}, gone...), "b")...), 0))

		st := h.settle(t)
		assert.Equal(t, StatusPlaying, st.Status)
		assert.Equal(t, "b", current(&st))

		var failure *queue.PlayError
		require.ErrorAs(t, st.Err, &failure)
		assert.Equal(t, "missing", failure.Title, "only the failed open is a failure")

		for _, ref := range gone {
			assert.Zero(t, h.opener.tries(ref), ref)
		}
	})

	t.Run("on next", func(t *testing.T) {
		t.Parallel()

		h := newSkippingHarness(t, uniform(10000, "a", "b"), gone...)
		require.NoError(t, h.c.Play(t.Context(), items(append(append([]string{"a"}, gone...), "b")...), 0))
		h.settle(t)

		require.NoError(t, h.c.Next(t.Context()))

		st := h.settle(t)
		assert.Equal(t, "b", current(&st))
		require.NoError(t, st.Err)

		for _, ref := range gone {
			assert.Zero(t, h.opener.tries(ref), ref)
		}
	})

	t.Run("ahead of the playing track", func(t *testing.T) {
		t.Parallel()

		h := newSkippingHarness(t, uniform(100, "a", "b"), gone...)
		require.NoError(t, h.c.Play(t.Context(), items(append(append([]string{"a"}, gone...), "b")...), 0))

		st := h.settle(t)
		assert.Equal(t, st.Queue[len(st.Queue)-1].ID, h.queuedNext(t), "b opens ahead")

		st = h.play(t, 150)
		assert.Equal(t, "b", current(&st))
		require.NoError(t, st.Err, "an unavailable entry is no failure")

		for _, ref := range gone {
			assert.Zero(t, h.opener.tries(ref), ref)
		}
	})
}

// TestUnavailableToTheEnd covers next with only unavailable entries after the current one. It
// stops at the end of the queue. With repeat all, it plays the current entry again.
func TestUnavailableToTheEnd(t *testing.T) {
	t.Parallel()

	h := newSkippingHarness(t, uniform(10000, "a"), "u1", "u2")
	require.NoError(t, h.c.Play(t.Context(), items("a", "u1", "u2"), 0))
	h.settle(t)

	require.NoError(t, h.c.Next(t.Context()))

	st := h.settle(t)
	assert.Equal(t, StatusStopped, st.Status)
	assert.Zero(t, h.opener.tries("u1"))
	assert.Zero(t, h.opener.tries("u2"))

	require.NoError(t, h.c.SetRepeat(t.Context(), queue.RepeatAll))
	require.NoError(t, h.c.Jump(t.Context(), st.Queue[0].ID))
	h.settle(t)
	require.NoError(t, h.c.Next(t.Context()))

	st = h.settle(t)
	assert.Equal(t, StatusPlaying, st.Status)
	assert.Equal(t, "a", current(&st))
	assert.Zero(t, h.opener.tries("u1"))
}

// TestUnavailableWithout covers an opener that knows of nothing unavailable, whose entries are
// never known to be. It also covers an entry that is not queued, which is not known to be either.
func TestUnavailableWithout(t *testing.T) {
	t.Parallel()

	eng := engine.NewEngine(testRate)
	sink := audiotest.NewSink(eng, testRate, testAhead)
	fake := &fakeOpener{frames: uniform(10000, "a")}

	plain := New(sink, eng, fake, Options{})
	assert.False(t, plain.unavailable(1))

	skipping := New(sink, eng, &skippingOpener{fakeOpener: fake, gone: map[string]bool{"a": true}}, Options{})
	assert.False(t, skipping.unavailable(1), "an entry that is not queued")
	assert.Equal(t, uint64(0), skipping.playable(0, 0))
}
