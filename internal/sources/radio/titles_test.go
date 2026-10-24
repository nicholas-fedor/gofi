// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// titleShower records the titles it is handed, and fails each one with err when it is set.
type titleShower struct {
	// shown receives each title with its source and reference.
	shown chan [3]string
	// err is what each call returns.
	err error
}

// errShowerStopped is what a shower that takes no more titles returns.
var errShowerStopped = errors.New("controller stopped")

// SetStreamTitle records the title.
//
// Parameters:
//   - source: the source of the stream.
//   - ref: the stream.
//   - title: the title.
//
// Returns:
//   - error: the shower's failure.
func (s *titleShower) SetStreamTitle(_ context.Context, source, ref, title string) error {
	s.shown <- [3]string{source, ref, title}

	return s.err
}

// TestTitles covers Set never blocking, and Next taking each station's latest title, the
// station that waited longest first, so a station opened ahead of time keeps the title of the one
// on air. It also covers Next ending with its context.
func TestTitles(t *testing.T) {
	t.Parallel()

	titles := NewTitles()
	titles.Set("a", "first")
	titles.Set("b", "ahead")
	titles.Set("a", "second")

	for _, want := range [][2]string{{"a", "second"}, {"b", "ahead"}} {
		ref, title, ok := titles.Next(t.Context())
		require.True(t, ok)
		assert.Equal(t, want, [2]string{ref, title})
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, _, ok := titles.Next(ctx)
	assert.False(t, ok, "nothing waits, so the context ends the wait")
}

// TestTitlesForward covers forwarding titles as the radio source's, ending with the context,
// and ending once the controller takes no more titles.
func TestTitlesForward(t *testing.T) {
	t.Parallel()

	titles := NewTitles()
	shower := &titleShower{shown: make(chan [3]string, 1), err: nil}
	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { titles.Forward(ctx, shower) })
	titles.Set("station", "On air")
	assert.Equal(t, [3]string{sources.RadioKey, "station", "On air"}, <-shower.shown)
	cancel()
	wg.Wait()

	shower.err = errShowerStopped

	wg.Go(func() { titles.Forward(t.Context(), shower) })
	titles.Set("station", "Next")
	assert.Equal(t, [3]string{sources.RadioKey, "station", "Next"}, <-shower.shown)
	wg.Wait()
}
