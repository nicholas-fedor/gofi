// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package warm

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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
	// mu guards every field, since the warms run outside the update loop.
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
func (w *fakeWarmer) Unavailable(ref string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.gone[ref]
}

// seen returns the refs warmed and canceled so far.
func (w *fakeWarmer) seen() (warmed, canceled []string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.warmed), slices.Clone(w.canceled)
}

// Warmer returns the fake warmer for the key tube.
//

func (f fakeWarmers) Warmer(key string) (source.Warmer, bool) {
	if key != "tube" {
		return nil, false
	}

	return f.tube, true
}

// newRig returns warms over the fake warmer, and the time the tests start at.
func newRig(t *testing.T) (*Warms, *fakeWarmer, time.Time) {
	t.Helper()

	tube := &fakeWarmer{gone: map[string]bool{}}

	return New(t.Context(), fakeWarmers{tube: tube}), tube, time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)
}

// rowAt returns what the frame shows with a row of the tube source under the cursor.
func rowAt(ref string) *Shown {
	return &Shown{Row: Target{Source: "tube", Ref: ref}, Opened: Target{}, First: Target{}, Loaded: false}
}

// TestDwell covers a burst of cursor moves warming the last row alone, once it has rested for
// 400 ms. The dwells of the rows the cursor left end with nothing, a row that has not rested long
// waits the rest, and the warm's end frees its slot.
func TestDwell(t *testing.T) {
	t.Parallel()

	w, tube, at := newRig(t)

	for _, ref := range []string{"a", "b", "c"} {
		assert.NotNil(t, w.Follow(rowAt(ref), at), "the dwell of %s", ref)
	}

	assert.Nil(t, w.Follow(rowAt("c"), at), "a row that stays starts no new dwell")

	cmd, ok := w.Land(dueMsg{gen: w.gen - 1}, at)
	assert.True(t, ok)
	assert.Nil(t, cmd, "the dwell of a row the cursor left ends with nothing")

	cmd, _ = w.Land(dueMsg{gen: w.gen}, at.Add(dwellTime/2))
	assert.NotNil(t, cmd, "a row that has not rested long waits the rest")
	assert.Empty(t, w.row.target.Ref)

	cmd, _ = w.Land(dueMsg{gen: w.gen}, at.Add(dwellTime))
	require.NotNil(t, cmd)

	_, ok = w.Land(cmd(), at)
	assert.True(t, ok)

	warmed, _ := tube.seen()
	assert.Equal(t, []string{"c"}, warmed, "only the last row warms")
	assert.Nil(t, w.row.cancel, "the warm's end frees it")

	_, ok = w.Land(tea.FocusMsg{}, at)
	assert.False(t, ok, "another message is left alone")
}

// TestDwellNothing covers rows that warm nothing: one of a source that warms nothing, no row, and
// a row its source found cannot play, which never warms.
func TestDwellNothing(t *testing.T) {
	t.Parallel()

	w, tube, at := newRig(t)

	assert.Nil(t, w.Follow(&Shown{Row: Target{Source: "local", Ref: "a.flac"}}, at))
	assert.Nil(t, w.Follow(&Shown{}, at))

	tube.gone["gone"] = true

	require.NotNil(t, w.Follow(rowAt("gone"), at))

	cmd, _ := w.Land(dueMsg{gen: w.gen}, at.Add(dwellTime))
	assert.Nil(t, cmd, "an unavailable item never warms")
}

// TestFirstEntry covers the first entry of a playlist's detail warming once its entries load,
// once for each playlist, and that warm being canceled as the detail closes.
func TestFirstEntry(t *testing.T) {
	t.Parallel()

	w, tube, at := newRig(t)
	tube.hold = true

	list := Target{Source: "tube", Ref: "PL1"}
	loading := &Shown{Row: Target{}, Opened: list, First: Target{}, Loaded: false}
	assert.Nil(t, w.Follow(loading, at), "nothing warms before the entries load")

	loaded := &Shown{Row: Target{}, Opened: list, First: Target{Source: "tube", Ref: "first"}, Loaded: true}
	cmd := w.Follow(loaded, at)
	require.NotNil(t, cmd)
	assert.Nil(t, w.Follow(loaded, at), "the same playlist warms its first entry once")

	done := make(chan tea.Msg, 1)

	go func() { done <- cmd() }()

	assert.Nil(t, w.Follow(&Shown{}, at))

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("closing the detail did not cancel the warm of its first entry")
	}

	_, canceled := tube.seen()
	assert.Equal(t, []string{"first"}, canceled)

	empty := &Shown{Row: Target{}, Opened: Target{Source: "tube", Ref: "PL2"}, First: Target{}, Loaded: true}
	assert.Nil(t, w.Follow(empty, at), "a playlist with no entries warms nothing")
}

// TestCanceled covers the cursor moving on, which cancels the warm of the row it left.
func TestCanceled(t *testing.T) {
	t.Parallel()

	w, tube, at := newRig(t)
	tube.hold = true

	w.Follow(rowAt("a"), at)

	cmd, _ := w.Land(dueMsg{gen: w.gen}, at.Add(dwellTime))
	require.NotNil(t, cmd)

	done := make(chan tea.Msg, 1)

	go func() { done <- cmd() }()

	w.Follow(rowAt("b"), at)

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the warm of the row the cursor left was not canceled")
	}

	_, canceled := tube.seen()
	assert.Equal(t, []string{"a"}, canceled)
}
