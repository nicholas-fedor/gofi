// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// warmLister is a YouTube source's browser that also warms its videos, recording each warm, and
// reports the videos a test marks unavailable.
type warmLister struct {
	*fakePlaylists

	// gone holds the refs of the videos marked unavailable.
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

// The fake warms as the YouTube source does.
var _ source.Warmer = (*warmLister)(nil)

// Warm records the warm, and while held, waits for its context to end.
//
// Parameters:
//   - ctx: ends a held warm.
//   - ref: the video.
//
// Returns:
//   - error: the end of a held warm, or nil.
func (w *warmLister) Warm(ctx context.Context, ref string) error {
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

// Unavailable reports whether the test marked the video.
//
// Parameters:
//   - ref: the video.
//
// Returns:
//   - bool: whether it is marked.
func (w *warmLister) Unavailable(ref string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.gone[ref]
}

// seen returns the refs warmed and canceled so far.
//
// Returns:
//   - []string: the warmed refs.
//   - []string: the canceled ones.
func (w *warmLister) seen() ([]string, []string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.warmed), slices.Clone(w.canceled)
}

// reset forgets the warms so far.
func (w *warmLister) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.warmed, w.canceled = nil, nil
}

// warmModel builds the playlists model over a YouTube source that warms, with the Playlists
// view open on the detail of its first playlist and the model's clock stopped after it.
//
// Parameters:
//   - t: the test.
//   - gone: the refs of the videos marked unavailable.
//
// Returns:
//   - *Model: the model.
//   - *warmLister: the source's browser.
//   - *mocks.MockControls: the controller mock, for setting expectations.
//   - func(time.Duration): moves the model's clock on.
func warmModel(t *testing.T, gone ...string) (*Model, *warmLister, *mocks.MockControls, func(time.Duration)) {
	t.Helper()

	lister := &warmLister{fakePlaylists: newFakePlaylists(), gone: map[string]bool{}}
	for _, ref := range gone {
		lister.gone[ref] = true
	}

	src := youtubeLister(lister.fakePlaylists)
	src.Browser, src.Lists = lister, lister
	src = withCapabilities(src)

	m, ctrl := playlistsModelWith(t, nil, src)

	pressAndLoad(t, m, tabPress(tabPlaylists))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, m.view.lists.Detailed())

	at := time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)
	m.view.now = func() time.Time { return at }

	return m, lister, ctrl, func(by time.Duration) { at = at.Add(by) }
}

// TestWarmPlaylist covers the warms of a YouTube playlist's detail: its first entry warms as it
// opens, and a burst of cursor moves warms the last row alone, once it has rested for
// warmDwell by the model's clock, while the dwells of the rows the cursor left end with nothing.
func TestWarmPlaylist(t *testing.T) {
	t.Parallel()

	m, lister, _, advance := warmModel(t)
	videos := lister.videos

	warmed, _ := lister.seen()
	assert.Contains(t, warmed, videos[0].Ref, "the first entry warms as the detail opens")

	lister.reset()

	for range 3 {
		send(m, keyRune('j'))
	}

	gen := m.view.warm.gen

	assert.Nil(t, send(m, warmDueMsg{gen: gen - 1}), "the dwell of a row the cursor left ends with nothing")
	assert.NotNil(t, send(m, warmDueMsg{gen: gen}), "a row that has not rested long waits the rest")
	assert.Empty(t, m.view.warm.row.target.ref)

	advance(warmDwell)

	cmd := send(m, warmDueMsg{gen: gen})
	require.NotNil(t, cmd)
	drain(t, m, cmd)

	warmed, _ = lister.seen()
	assert.Equal(t, []string{videos[3].Ref}, warmed, "only the last row warms")
	assert.Nil(t, m.view.warm.row.cancel, "the warm's end frees it")
}

// TestWarmCanceled covers a warm that no longer matters: the cursor moving on cancels the warm
// of the row it left, and closing the detail cancels the warm of its first entry.
func TestWarmCanceled(t *testing.T) {
	t.Parallel()

	m, lister, _, advance := warmModel(t)

	lister.mu.Lock()
	lister.hold = true
	lister.mu.Unlock()

	send(m, keyRune('j'))
	advance(warmDwell)

	warm := send(m, warmDueMsg{gen: m.view.warm.gen})
	require.NotNil(t, warm)

	done := make(chan tea.Msg, 1)

	go func() { done <- warm() }()

	send(m, keyRune('j'))

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the warm of the row the cursor left was not canceled")
	}

	_, canceled := lister.seen()
	assert.Equal(t, []string{lister.videos[1].Ref}, canceled)

	m.view.warm.first.cancel, m.view.warm.first.target = nil, warmTarget{key: boardYouTubeKey, ref: "first"}

	stopped := false
	m.view.warm.first.cancel = func() { stopped = true }

	drain(t, m, send(m, keyCode(tea.KeyEscape)))
	assert.False(t, m.view.lists.Detailed())
	assert.True(t, stopped, "closing the detail cancels the warm of its first entry")
}
