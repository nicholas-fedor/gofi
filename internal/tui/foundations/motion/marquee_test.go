// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package motion

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// marqueeText is a title too wide for the tests' 8 cells.
const marqueeText = "Everything in Its"

// TestScroll covers a marquee through its round:
//   - a text that fits shows whole, and asks for no frame.
//   - a cut text rests cut short for 0.9 s, and asks for the frame that ends the rest.
//   - it then moves a cell each 125 ms and asks for the frame of each move.
//   - after the text and its gap of three spaces have gone by, it rests again.
func TestScroll(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		clock := New(time.Now, true)

		assert.Equal(t, "Kid A", clock.Scroll("Kid A", 8))
		assert.Nil(t, clock.Drawn(), "a text that fits needs no frame")

		start := time.Now()

		assert.Equal(t, "Everyth…", clock.Scroll(marqueeText, 8))
		assert.Equal(t, marqueeRest, frameAfter(t, clock.Drawn()), "the rest ends after 0.9 s")

		time.Sleep(3 * marqueeStep)
		assert.Equal(t, "rything ", clock.Scroll(marqueeText, 8), "three cells in")
		assert.Equal(t, marqueeStep, frameAfter(t, clock.Drawn()), "the next move")

		// The text and its gap, 20 cells, take 2.5 s, then the round starts again.
		time.Sleep(time.Until(start.Add(marqueeRest + 20*marqueeStep)))
		assert.Equal(t, "Everyth…", clock.Scroll(marqueeText, 8), "at rest again")
		clock.Drawn()
	})
}

// TestScrollForgets covers a marquee the frame did not draw, which starts at rest when it shows
// again. With motion off, a cut text rests and asks for no frame.
func TestScrollForgets(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		clock := New(time.Now, true)

		clock.Scroll(marqueeText, 8)
		clock.Drawn()
		time.Sleep(time.Second)
		assert.Equal(t, "Everythi", clock.Scroll(marqueeText, 8), "it scrolls while it shows")
		clock.Drawn()

		clock.Drawn()
		assert.Equal(t, "Everyth…", clock.Scroll(marqueeText, 8), "a frame without it forgot it")
		clock.Drawn()

		clock.Msg(SettingMsg{On: false})
		time.Sleep(2 * time.Second)
		assert.Equal(t, "Everyth…", clock.Scroll(marqueeText, 8))
		assert.Nil(t, clock.Drawn())
	})
}

// TestSchedule covers one frame pending at a time. A later wish waits for the frame pending, and an
// earlier one comes first. A frame that comes before the scheduled one returns no other.
//
// A pending frame whose time passed without it coming is lost, and a new wish comes.
func TestSchedule(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		clock := New(time.Now, true)
		now := time.Now()

		require.NotNil(t, clock.schedule(now.Add(time.Second)))
		assert.Nil(t, clock.schedule(now.Add(2*time.Second)), "a later wish waits")
		assert.NotNil(t, clock.schedule(now.Add(time.Millisecond)), "an earlier wish comes first")

		assert.Nil(t, clock.frame(), "a frame before the one pending asks for none")

		time.Sleep(2 * time.Millisecond)
		assert.NotNil(t, clock.schedule(time.Now().Add(time.Second)), "the pending frame never came")
	})
}

// TestPhase covers a loop by the clock, which runs from 0 to 1 over its period, and Drawn returning
// the next frame while it shows. With motion off, or for no period, nothing moves.
func TestPhase(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, int64(350*time.Millisecond))
	clock := New(func() time.Time { return now }, true)

	phase, moving := clock.Phase(time.Second)
	assert.True(t, moving)
	assert.InDelta(t, 0.35, phase, 1e-9)
	require.NotNil(t, clock.Drawn(), "the loop asks for the next frame")

	_, moving = clock.Phase(0)
	assert.False(t, moving, "no period")

	clock.Msg(SettingMsg{On: false})
	_, moving = clock.Phase(time.Second)
	assert.False(t, moving, "motion off")
}
