// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"fmt"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/resample"
)

// Track is an open track handed to the [Engine], identified by its pointer.
type Track struct {
	dec      *decode.Decoded
	streamer beep.Streamer
	// level is the gain stage the track's frames pass through. The engine lock guards it once
	// the track is handed to the engine.
	level level
	// rate is the rate the track plays at, its own or the output's. The engine lock guards it once
	// the track is handed to the engine.
	rate int
}

// NewTrack wraps an open decoder for the engine.
//
// Parameters:
//   - dec: the decoder.
//   - gain: the factor every sample is multiplied by, such as the track's ReplayGain, or 1 to leave
//     them as they are. [Engine.SetGain] changes it later.
//
// Returns:
//   - *Track: the track, which plays at gain from its first frame.
func NewTrack(dec *decode.Decoded, gain float64) *Track {
	return &Track{dec: dec, streamer: nil, level: level{gain: gain, target: gain, step: 0, left: 0}, rate: 0}
}

// Close closes the track's decoder and its source.
//
// Returns:
//   - error: the decoder's close failure.
func (t *Track) Close() error {
	err := t.dec.Stream.Close()
	if err != nil {
		return fmt.Errorf("close track: %w", err)
	}

	return nil
}

// Decoded returns the track's decoder.
//
// Returns:
//   - *decode.Decoded: the decoder, which the track still owns.
func (t *Track) Decoded() *decode.Decoded {
	return t.dec
}

// resampleTrack builds the streamer of a track at the rate it plays at, resampling its decoder when
// the decoder's rate differs. The decoder streams guarded, so a decoder that panics ends its track.
//
// Parameters:
//   - track: the track, whose rate is set.
func resampleTrack(track *Track) {
	from := track.dec.Format.SampleRate
	decoder := decode.Guard(track.dec.Stream)

	if int(from) == track.rate {
		track.streamer = decoder

		return
	}

	track.streamer = resample.New(from, beep.SampleRate(track.rate), decoder)
}

// Reconnecting reports whether the track is a live stream whose connection ended and which is
// being redialed while it plays silence.
//
// Returns:
//   - bool: true while the track's stream redials.
func (t *Track) Reconnecting() bool {
	live, ok := t.dec.Stream.(*decode.Live)

	return ok && live.Reconnecting()
}

// silenced returns how many silent frames the track's decoder has played for stalls.
//
// Returns:
//   - int64: the frames of silence at the decoder's rate, or 0 for a decoder that never stalls.
func (t *Track) silenced() int64 {
	buffered, ok := t.dec.Stream.(*decode.Buffered)
	if !ok {
		return 0
	}

	return buffered.Silenced()
}

// stalled returns how many of the frames the track last streamed were silence for a stall. Call
// it with the engine lock held.
//
// Parameters:
//   - before: what silenced returned before the frames were streamed.
//
// Returns:
//   - int: the frames of silence, at the rate the track plays at.
func (t *Track) stalled(before int64) int {
	after := t.silenced()
	if after == before {
		return 0
	}

	// The totals convert whole, so rounding never adds up over many stalls.
	from, to := int64(t.dec.Format.SampleRate), int64(t.rate)

	return int(after*to/from - before*to/from)
}
