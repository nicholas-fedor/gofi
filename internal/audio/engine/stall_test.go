// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"sync"
	"testing"
	"testing/synctest"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
)

// gateStream decodes frames whose left channel is the frame index. Past its gate frame it waits
// until the gate opens, which closing it does.
type gateStream struct {
	seqStream

	// open is closed when the server sends again.
	open chan struct{}
	// once guards the close of open.
	once sync.Once
	// gate is the frame the decoder waits at.
	gate int
}

// Stream waits at the gate frame until the gate opens and then decodes on.
//
// Parameters:
//   - samples: the frames to fill.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false at the end of the stream.
func (g *gateStream) Stream(samples [][2]float64) (int, bool) {
	if g.pos >= g.gate {
		<-g.open
	} else {
		samples = samples[:min(len(samples), g.gate-g.pos)]
	}

	return g.seqStream.Stream(samples)
}

// Close opens the gate.
//
// Returns:
//   - error: always nil.
func (g *gateStream) Close() error {
	g.once.Do(func() { close(g.open) })

	return nil
}

// TestEngineStallHoldsPosition covers a remote track whose server stalls partway through.
//
// The engine plays the silent frames the track gives meanwhile, and the track's position holds
// where its audio stopped instead of running on through the silence. Once the server sends again,
// the position runs on from there. A long stall that spans many reads holds the position with one
// pair of segments.
func TestEngineStallHoldsPosition(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stream := &gateStream{id: 1, frames: 2000, open: make(chan struct{}), gate: 400}
		format := beep.Format{SampleRate: testRate, NumChannels: 2, Precision: 2}
		feed := decode.Feed{
			Decoded: &decode.Decoded{Stream: stream, Format: format, Frames: 2000, Seekable: false, Live: nil},
			Stop:    stream,
		}

		dec, err := decode.NewBuffered(t.Context(), feed)
		require.NoError(t, err)

		track := NewTrack(dec, 1)
		eng := newEngine(testRate)

		eng.Load(track, 0)

		synctest.Wait()
		assert.Equal(t, [2]float64{399, 1}, pull(eng, 400)[399], "the audio before the stall plays")
		assert.Equal(t, ms(400), eng.Position(0).Elapsed)

		for range 3 {
			assert.Equal(t, make([][2]float64, 100), pull(eng, 100), "the stall plays silence")
		}

		assert.Len(t, eng.segments, 3, "one stall holds the position with one pair of segments")
		assert.Equal(t, ms(400), eng.Position(150).Elapsed, "the position holds over the stall")
		assert.Equal(t, ms(400), eng.Position(0).Elapsed, "the position holds through the stall's end")

		require.NoError(t, stream.Close())
		synctest.Wait()

		pull(eng, 300)
		assert.Equal(t, ms(450), eng.Position(250).Elapsed, "the position runs on once the audio does")
		assert.Equal(t, ms(700), eng.Position(0).Elapsed)

		eng.Load(nil, 0)
		require.NoError(t, track.Close())
	})
}
