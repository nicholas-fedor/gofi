// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package motion

import (
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// frameAfter runs a frame command and returns how long it waited.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//   - cmd: the command.
//
// Returns:
//   - time.Duration: the wait before the frame came.
func frameAfter(t *testing.T, cmd tea.Cmd) time.Duration {
	t.Helper()

	require.NotNil(t, cmd)

	start := time.Now()
	msg := cmd()

	require.IsType(t, FrameMsg{}, msg)

	return time.Since(start)
}

// TestAnimateFrames covers the frames of an animation. They come 60 a second until the animation
// ends, one at a time while several animations run, and stop at its end.
func TestAnimateFrames(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		clock := New(time.Now, true)

		cmd := clock.Animate(40 * time.Millisecond)
		assert.Nil(t, clock.Animate(20*time.Millisecond), "a frame is pending already")

		frames := 0
		for cmd != nil {
			assert.Equal(t, time.Second/60, frameAfter(t, cmd))

			frames++
			cmd = clock.frame()
		}

		assert.Equal(t, 3, frames, "frames come until 40 ms have passed")
		assert.NotNil(t, clock.Animate(time.Millisecond), "a new animation asks for a frame again")
	})
}

// TestFocus covers the frames coming 20 a second while the terminal has lost focus, and 60 again
// once it has focus or the TUI opens on another terminal. The clock takes no other message.
func TestFocus(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		clock := New(time.Now, true)

		assert.False(t, clock.Blurred(), "a terminal that told nothing")

		clock.Msg(tea.BlurMsg{})
		assert.True(t, clock.Blurred())
		assert.Equal(t, time.Second/20, frameAfter(t, clock.Animate(time.Second)))

		clock.Msg(tea.FocusMsg{})
		assert.False(t, clock.Blurred())
		assert.Equal(t, time.Second/60, frameAfter(t, clock.frame()))

		_, took := clock.Msg(tea.KeyPressMsg{})
		assert.False(t, took, "a key press is not the clock's")

		clock.Msg(tea.BlurMsg{})
		clock.Reset()
		assert.False(t, clock.Blurred())
		assert.Equal(t, time.Second/60, frameAfter(t, clock.Animate(time.Second)),
			"another terminal starts focused, with no frame pending")
	})
}

// TestOff covers motion turned off. No frames come. Every animation is at its end and runs for no
// time. A pending frame returns no command for the next.
func TestOff(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC)
	clock := New(func() time.Time { return now }, true)

	require.NotNil(t, clock.Animate(time.Second))

	clock.Msg(SettingMsg{On: false})

	assert.Nil(t, clock.frame())
	assert.Nil(t, clock.Animate(time.Second))
	assert.InDelta(t, 1, clock.Progress(now, time.Second), 0)
	assert.Equal(t, time.Duration(0), clock.Span(time.Second))
}

// TestProgress covers the share of an animation that has passed. It is none before it starts, half
// midway, and the whole span at its end and after. An animation of no span is at its end at once.
func TestProgress(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC)

	// tests lists each moment with the share it finds.
	tests := []struct {
		// name names the case.
		name string
		// at is the time on the clock.
		at time.Time
		// span is the animation's span.
		span time.Duration
		// want is the share.
		want float64
	}{
		{name: "before", at: start.Add(-time.Second), span: time.Second, want: 0},
		{name: "start", at: start, span: time.Second, want: 0},
		{name: "midway", at: start.Add(500 * time.Millisecond), span: time.Second, want: 0.5},
		{name: "end", at: start.Add(time.Second), span: time.Second, want: 1},
		{name: "after", at: start.Add(time.Hour), span: time.Second, want: 1},
		{name: "no span", at: start, span: 0, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			clock := New(func() time.Time { return tt.at }, true)

			assert.InDelta(t, tt.want, clock.Progress(start, tt.span), 1e-9)
			assert.Equal(t, tt.span, clock.Span(tt.span))
		})
	}
}

// TestNil covers a nil clock, which a stack built without one has. It animates nothing and tells
// the time.
func TestNil(t *testing.T) {
	t.Parallel()

	var clock *Motion

	assert.Nil(t, clock.Animate(time.Second))
	assert.InDelta(t, 1, clock.Progress(time.Now(), time.Second), 0)
	assert.Equal(t, time.Duration(0), clock.Span(time.Second))
	assert.WithinDuration(t, time.Now(), clock.Now(), time.Minute)
}

// TestEase covers the curves, which both start at rest at 0 and end at 1, with ease out ahead of
// ease in.
func TestEase(t *testing.T) {
	t.Parallel()

	for _, ease := range []func(float64) float64{EaseIn, EaseOut} {
		assert.InDelta(t, 0, ease(0), 1e-9)
		assert.InDelta(t, 1, ease(1), 1e-9)
	}

	assert.InDelta(t, 0.125, EaseIn(0.5), 1e-9)
	assert.InDelta(t, 0.875, EaseOut(0.5), 1e-9)
}
