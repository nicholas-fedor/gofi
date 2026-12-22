// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// flacStream plays a FLAC file or stream.
//
// Silence takes the place of damaged frames, so the audio after them plays at its own time.
type flacStream struct {
	// closer closes the source.
	closer io.Closer
	// frames reads the frames.
	frames *flacFrames
	// block is the frame being played, or nil before the first one and after the last.
	block *flacFrame
	// err is the failure that ended the stream, or nil.
	err error
	// damaged counts the silent samples played in place of damaged ones.
	damaged *atomic.Int64
	// scale turns a sample into a value from -1 to 1.
	scale float64
	// position is the next sample to play.
	position int64
	// silence is how many silent samples play before block.
	silence int64
	// used is how many samples of block have played.
	used int
	// ended reports whether the last frame has been read.
	ended bool
}

// flacGap is the most seconds of silence played for a gap in a stream of unknown length.
const flacGap = 5

// errFlacAudio is returned for a FLAC file without an intact frame.
var errFlacAudio = errors.New("no intact audio")

// decodeFLAC starts decoding a FLAC file or stream. A source that implements [io.Seeker] can seek to
// any sample.
//
// Parameters:
//   - src: the source, which the stream closes.
//
// Returns:
//   - *flacStream: the stream.
//   - beep.Format: its format.
//   - error: the failure to read the metadata or to find an intact frame.
func decodeFLAC(src io.ReadCloser) (*flacStream, beep.Format, error) {
	frames, err := openFlacFrames(src)
	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("flac: %w", err)
	}

	depth := frames.info.BitsPerSample
	stream := &flacStream{
		closer: src, frames: frames, block: nil, err: nil, damaged: &atomic.Int64{},
		scale: 1 / float64(uint64(1)<<(depth-1)), position: frames.origin, silence: 0, used: 0, ended: false,
	}

	stream.load()

	switch {
	case stream.err != nil:
		return nil, beep.Format{}, stream.err
	case stream.block == nil:
		return nil, beep.Format{}, fmt.Errorf("flac: %w", errFlacAudio)
	default:
	}

	return stream, beep.Format{
		SampleRate: beep.SampleRate(frames.info.SampleRate), NumChannels: int(frames.info.NChannels),
		Precision: int(depth / 8), //nolint:mnd // Bits in a byte.
	}, nil
}

// Close closes the source.
//
// Returns:
//   - error: the close failure.
func (s *flacStream) Close() error {
	return s.closer.Close() //nolint:wrapcheck // The file's failure passes through as it is.
}

// Err returns the failure that ended the stream.
//
// Returns:
//   - error: the failure, or nil.
func (s *flacStream) Err() error {
	return s.err
}

// Len returns the stream's length in samples.
//
// Returns:
//   - int: the length, or 0 when the file does not say.
func (s *flacStream) Len() int {
	return int(s.frames.length())
}

// Position returns the next sample to play.
//
// Returns:
//   - int: the sample.
func (s *flacStream) Position() int {
	return int(s.position)
}

// Seek moves to a sample.
//
// Parameters:
//   - target: the sample, from 0 up to the length.
//
// Returns:
//   - error: [audio.ErrNotSeekable] for a stream that cannot seek, or the read failure.
func (s *flacStream) Seek(target int) error {
	if s.frames.seeker == nil || target < 0 || target > s.Len() {
		return fmt.Errorf("flac: %w", audio.ErrNotSeekable)
	}

	first, err := s.frames.seek(int64(target))
	if err != nil {
		return fmt.Errorf("flac: %w", err)
	}

	s.block, s.err, s.position, s.silence, s.used, s.ended = nil, nil, first, 0, 0, false

	for left := int64(target) - first; left > 0; left = int64(target) - s.position {
		if s.skip(left) == 0 {
			break
		}
	}

	return s.err
}

// Stream fills samples with decoded audio.
//
// Parameters:
//   - samples: where the audio goes.
//
// Returns:
//   - int: how many samples were filled.
//   - bool: false at the end of the stream or after a failure, once no sample was filled.
func (s *flacStream) Stream(samples [][2]float64) (int, bool) {
	filled := 0

	for filled < len(samples) && s.ready() {
		rest := samples[filled:]

		if s.silence > 0 {
			rest = rest[:min(int64(len(rest)), s.silence)]
			clear(rest)
			s.damaged.Add(int64(len(rest)))
		} else {
			rest = rest[:min(len(rest), int(s.block.BlockSize)-s.used)]
			s.copyBlock(rest)
		}

		filled += int(s.skip(int64(len(rest))))
	}

	return filled, filled > 0
}

// copyBlock copies the next samples of the frame being played. It takes the first two channels, or
// the only one twice.
//
// Parameters:
//   - dst: where the samples go, at most as many as the frame has left.
func (s *flacStream) copyBlock(dst [][2]float64) {
	left := s.block.Subframes[0].Samples[s.used:]
	right := left

	if len(s.block.Subframes) > 1 {
		right = s.block.Subframes[1].Samples[s.used:]
	}

	for i := range dst {
		dst[i] = [2]float64{float64(left[i]) * s.scale, float64(right[i]) * s.scale}
	}
}

// load reads the next intact frame and works out the silence before it.
//
// The stream ends at the end of the source. That is a failure when the file is cut short, with fewer
// samples than it says.
func (s *flacStream) load() {
	length := s.frames.length()

	next, err := s.frames.next(s.position, true)
	if err != nil {
		s.block, s.used, s.ended = nil, 0, true
		s.silence = max(s.frames.lost-s.position, 0)

		switch {
		case !errors.Is(err, io.EOF):
			s.err = fmt.Errorf("flac: %w", err)
		case length > 0 && s.position+s.silence < length:
			s.err = fmt.Errorf("flac: %w", io.ErrUnexpectedEOF)
		default:
		}

		return
	}

	s.block, s.used, s.silence = next, 0, 0

	if next.resynced {
		s.silence = next.first - s.position

		if length == 0 {
			s.silence = min(s.silence, flacGap*int64(s.frames.info.SampleRate))
		}
	}
}

// ready reads the next frame once everything read has played.
//
// Returns:
//   - bool: whether there is audio to play.
func (s *flacStream) ready() bool {
	for s.silence == 0 && (s.block == nil || s.used >= int(s.block.BlockSize)) {
		if s.ended {
			return false
		}

		s.load()
	}

	return true
}

// skip moves past the next samples, up to the end of the silence or of the frame being played.
//
// Parameters:
//   - samples: how many samples to pass at most.
//
// Returns:
//   - int64: how many samples were passed, or 0 at the end of the stream.
func (s *flacStream) skip(samples int64) int64 {
	if !s.ready() {
		return 0
	}

	passed := min(samples, s.silence)

	if s.silence > 0 {
		s.silence -= passed
	} else {
		passed = min(samples, int64(s.block.BlockSize)-int64(s.used))

		s.used += int(passed)
	}

	s.position += passed

	return passed
}
