// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package warm

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakeWarmer warms the items of one source, recording each warm, and reports the items a test
// marks unavailable.
type fakeWarmer struct {
	// gone holds the refs of the items marked unavailable.
	gone map[string]bool
	// warmed records the refs warmed, in order.
	warmed []string
	// canceled records the refs whose warm ended with its context.
	canceled []string
	// mu guards every field, since the warms run outside the caller's loop.
	mu sync.Mutex
	// hold makes each warm last until its context ends.
	hold bool
}

// fakeWarmers finds the fake warmer under the key tube, and no other.
type fakeWarmers struct {
	// tube is the warmer.
	tube *fakeWarmer
}

// The fakes warm as a source does.
var (
	_ source.Warmer = (*fakeWarmer)(nil)
	_ Warmers       = fakeWarmers{}
)

// Warm records the warm, and while held, waits for its context to end.
//
// Parameters:
//   - ctx: ends a held warm.
//   - ref: the item's ref.
//
// Returns:
//   - error: the context's error.
func (w *fakeWarmer) Warm(ctx context.Context, ref string) error {
	w.mu.Lock()
	w.warmed = append(w.warmed, ref)
	hold := w.hold
	w.mu.Unlock()

	if !hold {
		return nil
	}

	<-ctx.Done()

	w.mu.Lock()
	defer w.mu.Unlock()

	w.canceled = append(w.canceled, ref)

	return ctx.Err()
}

// Unavailable reports whether the test marked the item.
//
// Parameters:
//   - ref: the item's ref.
//
// Returns:
//   - bool: whether it is unavailable.
func (w *fakeWarmer) Unavailable(ref string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.gone[ref]
}

// seen returns the refs warmed and canceled so far.
//
// Returns:
//   - warmed: a copy of the refs warmed.
//   - canceled: a copy of the refs whose warm was canceled.
func (w *fakeWarmer) seen() (warmed, canceled []string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.warmed), slices.Clone(w.canceled)
}

// Warmer returns the fake warmer for the key tube.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Warmer: the warmer.
//   - bool: false for any other key.
func (f fakeWarmers) Warmer(key string) (source.Warmer, bool) {
	if key != "tube" {
		return nil, false
	}

	return f.tube, true
}

// newRig returns warms over the fake warmer, and the time the tests start at.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Warms: the warms.
//   - *fakeWarmer: the fake warmer.
//   - time.Time: the start time.
func newRig(t *testing.T) (*Warms, *fakeWarmer, time.Time) {
	t.Helper()

	tube := &fakeWarmer{gone: map[string]bool{}}

	return New(t.Context(), fakeWarmers{tube: tube}), tube, time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)
}

// rowAt returns what the frame shows with a row of the tube source under the cursor.
//
// Parameters:
//   - ref: the item's ref.
//
// Returns:
//   - *Shown: what the frame shows.
func rowAt(ref string) *Shown {
	return &Shown{Row: Target{Source: "tube", Ref: ref}, Opened: Target{}, First: Target{}, Loaded: false}
}

// dueOf returns the end of the dwell with a number.
//
// Parameters:
//   - gen: the number of the dwell.
//
// Returns:
//   - Landed: its end.
func dueOf(gen uint64) Landed {
	return Landed{due: &due{gen: gen}, warmed: nil}
}

// TestDwell covers a burst of cursor moves warming the last row alone, once it has rested for 400
// ms.
//
// The step of a dwell waits that long before it returns, and the dwells of the rows the cursor left
// end with nothing. The end of the warm frees its slot, and the zero Landed ends nothing.
func TestDwell(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		w, tube, at := newRig(t)

		var last []Step

		for _, ref := range []string{"a", "b", "c"} {
			last = w.Follow(rowAt(ref), at)
			assert.NotEmpty(t, last, "the dwell of %s", ref)
		}

		assert.Empty(t, w.Follow(rowAt("c"), at), "a row that stays starts no new dwell")

		started := time.Now()
		landed := last[0]()

		assert.Equal(t, dwellTime, time.Since(started), "a dwell waits 400 ms")
		assert.Equal(t, dueOf(w.gen), landed, "a dwell lands its own end")

		assert.Empty(t, w.Land(dueOf(w.gen-1), at), "the dwell of a row the cursor left ends with nothing")

		assert.NotEmpty(t, w.Land(dueOf(w.gen), at.Add(dwellTime/2)), "a row that has not rested long waits the rest")
		assert.Empty(t, w.row.target.Ref)

		steps := w.Land(dueOf(w.gen), at.Add(dwellTime))
		require.Len(t, steps, 1)

		landed = steps[0]()
		require.NotNil(t, landed.warmed, "a warm lands its own end")
		assert.Empty(t, w.Land(landed, at))

		warmed, _ := tube.seen()
		assert.Equal(t, []string{"c"}, warmed, "only the last row warms")
		assert.Nil(t, w.row.cancel, "the warm's end frees it")

		assert.Empty(t, w.Land(Landed{due: nil, warmed: nil}, at), "the zero Landed ends nothing")
	})
}

// TestDwellNothing covers rows that warm nothing. The first is of a source that warms nothing, the
// second is no row, and the third is one its source found cannot play. It also covers a dwell whose
// warms' context ends, which delivers nothing at once.
func TestDwellNothing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		w, tube, at := newRig(t)

		assert.Empty(t, w.Follow(&Shown{Row: Target{Source: "local", Ref: "a.flac"}}, at))
		assert.Empty(t, w.Follow(&Shown{}, at))

		tube.gone["gone"] = true

		require.NotEmpty(t, w.Follow(rowAt("gone"), at))
		assert.Empty(t, w.Land(dueOf(w.gen), at.Add(dwellTime)), "an unavailable item never warms")

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		started := time.Now()
		landed := dwell(ctx, 1, dwellTime)()

		assert.Zero(t, time.Since(started), "a dwell whose context ended waits no longer")
		assert.Equal(t, Landed{due: nil, warmed: nil}, landed)
	})
}

// TestFirstEntry covers the first entry of a playlist's detail warming once its entries load, once
// for each playlist, and that warm being canceled as the detail closes.
func TestFirstEntry(t *testing.T) {
	t.Parallel()

	w, tube, at := newRig(t)
	tube.hold = true

	list := Target{Source: "tube", Ref: "PL1"}
	loading := &Shown{Row: Target{}, Opened: list, First: Target{}, Loaded: false}
	assert.Empty(t, w.Follow(loading, at), "nothing warms before the entries load")

	loaded := &Shown{Row: Target{}, Opened: list, First: Target{Source: "tube", Ref: "first"}, Loaded: true}
	steps := w.Follow(loaded, at)
	require.Len(t, steps, 1)
	assert.Empty(t, w.Follow(loaded, at), "the same playlist warms its first entry once")

	done := make(chan Landed, 1)

	go func() { done <- steps[0]() }()

	assert.Empty(t, w.Follow(&Shown{}, at))

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the detail did not cancel the warm of its first entry")
	}

	_, canceled := tube.seen()
	assert.Equal(t, []string{"first"}, canceled)

	empty := &Shown{Row: Target{}, Opened: Target{Source: "tube", Ref: "PL2"}, First: Target{}, Loaded: true}
	assert.Empty(t, w.Follow(empty, at), "a playlist with no entries warms nothing")
}

// TestCanceled covers the cursor moving on, which cancels the warm of the row it left.
func TestCanceled(t *testing.T) {
	t.Parallel()

	w, tube, at := newRig(t)
	tube.hold = true

	w.Follow(rowAt("a"), at)

	steps := w.Land(dueOf(w.gen), at.Add(dwellTime))
	require.Len(t, steps, 1)

	done := make(chan Landed, 1)

	go func() { done <- steps[0]() }()

	w.Follow(rowAt("b"), at)

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the warm of the row the cursor left was not canceled")
	}

	_, canceled := tube.seen()
	assert.Equal(t, []string{"a"}, canceled)
}
