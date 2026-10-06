// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audiotest

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// counter fills each frame with its running index.
type counter struct {
	next float64
}

func (c *counter) Stream(dst [][2]float64) {
	for i := range dst {
		dst[i] = [2]float64{c.next, c.next}
		c.next++
	}
}

func TestSinkPausedPlaysNothing(t *testing.T) {
	t.Parallel()

	src := &counter{}
	sink := NewSink(src, 48000, 4)

	assert.Nil(t, sink.Advance(10))
	assert.Zero(t, sink.Buffered())
	assert.InDelta(t, 0.0, src.next, 0)
}

func TestSinkAdvance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		ahead int
		steps []int
		want  []float64
	}{
		{name: "smaller than read-ahead", ahead: 4, steps: []int{3}, want: []float64{0, 1, 2}},
		{name: "larger than read-ahead", ahead: 2, steps: []int{5}, want: []float64{0, 1, 2, 3, 4}},
		{name: "consecutive", ahead: 3, steps: []int{2, 2}, want: []float64{0, 1, 2, 3}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sink := NewSink(&counter{}, 48000, tt.ahead)
			sink.Play()

			var got []float64

			for _, n := range tt.steps {
				for _, frame := range sink.Advance(n) {
					got = append(got, frame[0])
				}
			}

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.ahead, sink.Buffered(), "read-ahead is topped up after playing")
		})
	}
}

func TestSinkVolume(t *testing.T) {
	t.Parallel()

	sink := NewSink(&counter{next: 2}, 48000, 1)
	sink.Play()
	sink.SetVolume(0.5)

	out := sink.Advance(1)
	require.Len(t, out, 1)
	assert.InDelta(t, 1.0, out[0][0], 1e-9)
	assert.InDelta(t, 0.5, sink.Volume(), 0)
}

func TestSinkFlush(t *testing.T) {
	t.Parallel()

	src := &counter{}
	sink := NewSink(src, 48000, 4)
	sink.Play()
	sink.Advance(1)
	require.Equal(t, 4, sink.Buffered())

	ran := false

	sink.Flush(func() {
		ran = true
		src.next = 100
	})

	assert.True(t, ran)
	assert.Zero(t, sink.Buffered())
	assert.Equal(t, 1, sink.Flushes())

	out := sink.Advance(1)
	require.Len(t, out, 1)
	assert.InDelta(t, 100.0, out[0][0], 0, "frames read before the flush are discarded")
}

func TestSinkStateAccessors(t *testing.T) {
	t.Parallel()

	sink := NewSink(&counter{}, 44100, 1)
	assert.Equal(t, 44100, sink.SampleRate())
	assert.False(t, sink.Playing())

	sink.Play()
	assert.True(t, sink.Playing())

	sink.Pause()
	assert.False(t, sink.Playing())

	require.NoError(t, sink.Err())

	errDevice := errors.New("device lost")
	sink.SetErr(errDevice)
	assert.ErrorIs(t, sink.Err(), errDevice)
}
