// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// frameCounter counts the frames pulled from it.
type frameCounter struct {
	frames atomic.Int64
}

// Stream counts the frames as pulled and fills them with silence.
//
// Parameters:
//   - dst: the frames to fill.
func (c *frameCounter) Stream(dst [][2]float64) {
	clear(dst)
	c.frames.Add(int64(len(dst)))
}

// TestNullOutputPullsInRealTime covers the null sink, which pulls frames at the sample rate while
// it plays, and none while it is paused or after its context ends.
func TestNullOutputPullsInRealTime(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		src := &frameCounter{}

		out, err := OpenNull(ctx, Options{AppName: "", SampleRate: 48000, DeviceBuffer: 0, StreamBuffer: 0}, src)
		require.NoError(t, err)

		time.Sleep(time.Second)
		synctest.Wait()
		assert.Zero(t, src.frames.Load(), "a paused sink pulls nothing")

		out.Play()
		time.Sleep(time.Second)
		synctest.Wait()
		assert.InDelta(t, 48000, src.frames.Load(), 480, "one second of frames, within one tick")

		out.Pause()

		pulled := src.frames.Load()

		time.Sleep(time.Second)
		synctest.Wait()
		assert.Equal(t, pulled, src.frames.Load(), "a paused sink stops pulling")

		out.Play()
		cancel()
		synctest.Wait()

		pulled = src.frames.Load()

		time.Sleep(time.Second)
		assert.Equal(t, pulled, src.frames.Load(), "the clock stops with its context")
	})
}

// TestNullOutputDevice covers the device-free answers of the null sink. It names itself null at the
// default rate in the float32 format, and its Flush runs the callback.
func TestNullOutputDevice(t *testing.T) {
	t.Parallel()

	out, err := OpenNull(t.Context(), Options{AppName: "", SampleRate: 0, DeviceBuffer: 0, StreamBuffer: 0},
		&frameCounter{})
	require.NoError(t, err)

	ran := false

	out.Flush(func() { ran = true })
	out.SetVolume(0.5)

	assert.True(t, ran, "Flush runs its callback")
	assert.Equal(t, DefaultSampleRate, out.SampleRate())
	assert.Zero(t, out.Buffered())
	assert.Equal(t, Device{Backend: "null", Format: "float32", SampleRate: DefaultSampleRate}, out.Device())
	assert.NoError(t, out.Err())
}
