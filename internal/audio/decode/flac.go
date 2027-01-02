// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/flac-decoder"
)

// flacStream plays a FLAC file or stream, in its own container or in Ogg, through package flac.
//
// Silence takes the place of damaged frames, so the audio after them plays at its own time.
type flacStream struct {
	// ctx is the context the stream was opened for, which bounds its seeks. The context lasts as
	// long as the stream plays.
	ctx context.Context //nolint:containedctx // beep's Seek takes no context.
	// closer closes the source.
	closer io.Closer
	// dec decodes the source.
	dec *flac.Decoder
	// err is the failure that ended the stream, or nil.
	err error
	// damaged counts the silent frames given in place of damaged ones.
	damaged *atomic.Int64
	// samples is where the decoder puts its interleaved samples.
	samples []int32
	// scale turns a sample into a value from -1 to 1.
	scale float64
	// channels is how many samples of each frame the decoder gives.
	channels int
	// end is the frame the stream stopped at before its source ended, or -1 while it plays.
	end int64
	// changed reports whether the stream stopped because its format changes there.
	changed bool
}

const (
	// bitsPerByte is the number of bits in a byte.
	bitsPerByte = 8
	// playing is the end of a stream that has not stopped.
	playing = -1
)

// errFlacAudio is returned for FLAC audio without a whole frame.
var errFlacAudio = errors.New("no intact audio")

// decodeFLAC starts decoding a FLAC file or stream, in its own container or in Ogg.
//
// A source that can seek is a file. Its length is known, and it can seek to any sample.
//
// Any other source is a stream. It may start partway through a track, such as after a seek or when
// joining an internet radio station. It then plays from its first frame.
//
// Parameters:
//   - ctx: bounds the search for the first frame, and the stream's seeks for as long as it plays.
//   - src: the source, which the stream closes.
//
// Returns:
//   - *flacStream: the stream.
//   - beep.Format: its format.
//   - error: the failure to read the metadata or to find a whole frame.
func decodeFLAC(ctx context.Context, src io.ReadCloser) (*flacStream, beep.Format, error) {
	var (
		dec *flac.Decoder
		err error
	)

	if file, seeks := src.(io.ReadSeeker); seeks {
		dec, err = flac.Open(ctx, file)
	} else {
		dec, err = flac.OpenStream(ctx, src)
	}

	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("flac: %w", err)
	}

	// A stream whose metadata reads opens without audio too.
	if dec.Stats().Frames == 0 {
		return nil, beep.Format{}, fmt.Errorf("flac: %w", errFlacAudio)
	}

	stream := &flacStream{
		ctx: ctx, closer: src, dec: dec, err: nil, damaged: &atomic.Int64{},
		samples: nil, scale: 0, channels: 0, end: playing, changed: false,
	}

	format := stream.adopt()

	return stream, format, nil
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

// Len returns the stream's length in frames.
//
// Returns:
//   - int: the length, or 0 for a stream that does not say.
func (s *flacStream) Len() int {
	length, known := s.dec.Len()
	if !known {
		info, _ := s.dec.StreamInfo()

		length = info.Samples
	}

	return int(length)
}

// Position returns the next frame to play.
//
// Returns:
//   - int: the frame.
func (s *flacStream) Position() int {
	if s.end != playing {
		return int(s.end)
	}

	return int(s.dec.Position())
}

// Seek moves to a frame. A stream that ended or failed plays on from there.
//
// Parameters:
//   - target: the frame, from 0 up to the length.
//
// Returns:
//   - error: the failure for a stream that cannot seek or a frame past either end, or the read
//     failure.
func (s *flacStream) Seek(target int) error {
	err := s.dec.Seek(s.ctx, int64(target))
	if err != nil {
		return fmt.Errorf("flac: %w", err)
	}

	s.err, s.end, s.changed = nil, playing, false

	return nil
}

// Stream fills samples with decoded frames. It takes the first two channels, or the only one twice.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false at the end of the stream or after a failure, once no frame was filled.
func (s *flacStream) Stream(samples [][2]float64) (int, bool) {
	filled := 0

	for filled < len(samples) {
		read := s.read(len(samples) - filled)
		if len(read) == 0 {
			break
		}

		for at := 0; at < len(read); at += s.channels {
			left, right := read[at], read[at+min(1, s.channels-1)]

			samples[filled] = [2]float64{float64(left) * s.scale, float64(right) * s.scale}
			filled++
		}
	}

	s.damaged.Store(s.dec.Stats().Silenced)

	return filled, filled > 0
}

// adopt prepares for the format of the decoder's next samples.
//
// Returns:
//   - beep.Format: the format.
func (s *flacStream) adopt() beep.Format {
	info := s.dec.Info()

	s.samples = make([]int32, 0, chunkFrames*info.Channels)[:chunkFrames*info.Channels]
	s.scale = 1 / float64(uint64(1)<<(info.BitDepth-1))
	s.channels = info.Channels

	return beep.Format{
		SampleRate: beep.SampleRate(info.SampleRate), NumChannels: info.Channels,
		Precision: info.BitDepth / bitsPerByte,
	}
}

// read decodes the next frames.
//
// A file ends at its length, even when another stream follows in it. The decoder still reads there,
// since that shows whether the file was cut short. Any other source plays on.
//
// Parameters:
//   - frames: the most frames to read.
//
// Returns:
//   - []int32: the interleaved samples, which the next read overwrites, or none once the stream
//     ended or failed.
func (s *flacStream) read(frames int) []int32 {
	if s.err != nil || s.end != playing {
		return nil
	}

	from := s.dec.Position()
	length, file := s.dec.Len()
	left := length - from

	if file && left > 0 {
		frames = min(frames, int(left))
	}

	read, err := s.dec.Read(s.samples[:min(frames*s.channels, len(s.samples))])

	// Another stream follows in the file.
	if file && left <= 0 && read > 0 {
		s.end = length

		return nil
	}

	s.record(err, from+int64(read/s.channels))

	return s.samples[:read]
}

// record notes why the decoder stopped. Its plain end needs no note, since the decoder stays there.
//
// Parameters:
//   - err: the decoder's error, or nil while it goes on.
//   - at: the frame it stopped at.
func (s *flacStream) record(err error, at int64) {
	switch {
	case err == nil, errors.Is(err, io.EOF):
	case errors.Is(err, flac.ErrFormatChanged):
		s.end, s.changed = at, true
	default:
		s.err = fmt.Errorf("flac: %w", err)
	}
}

// resume continues a stream that stopped at a change of format.
//
// Returns:
//   - beep.Format: the new format.
//   - bool: false for a stream that did not stop at one.
func (s *flacStream) resume() (beep.Format, bool) {
	if !s.changed {
		return beep.Format{}, false
	}

	s.end, s.changed = playing, false

	return s.adopt(), true
}
