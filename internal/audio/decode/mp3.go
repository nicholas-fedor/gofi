// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/gopxl/beep/v2"
	"github.com/hajimehoshi/go-mp3"

	"github.com/nicholas-fedor/gofi/internal/audio/header"
)

// mp3Stream decodes MP3 with go-mp3, which always gives 16-bit stereo. It reads the decoder's
// output a whole read at a time into a buffer it keeps. The beep decoder reads that output a
// frame at a time instead. It turns each sample into a float with one division, as the beep
// decoder does.
type mp3Stream struct {
	// closer closes the file.
	closer io.Closer
	// dec decodes the file.
	dec *mp3.Decoder
	// err is the first decode failure.
	err error
	// buf holds the bytes of one read, kept for the next.
	buf []byte
	// pos is the frame position.
	pos int
}

// Layout of go-mp3's output.
const (
	// mp3Channels is how many channels go-mp3 gives, whatever the file holds.
	mp3Channels = 2
	// mp3SampleBytes is the size of one sample.
	mp3SampleBytes = 2
	// mp3FrameBytes is the size of one frame.
	mp3FrameBytes = mp3Channels * mp3SampleBytes
	// mp3Scale turns a 16-bit sample into a float from -1 up to 1.
	mp3Scale = 1 << 15
)

// Finding the first whole frame of an MP3 stream joined partway through.
const (
	// mp3SyncWindow is the most of a stream read while looking for the first frame. It holds
	// dozens of frames at any bitrate, so a stream without a frame in it is not MP3.
	mp3SyncWindow = 64 << 10
	// mp3SyncChunk is how much is read at a time while looking.
	mp3SyncChunk = 4 << 10
	// id3Magic starts an ID3v2 tag, which go-mp3 skips on its own.
	id3Magic = "ID3"
)

// errMP3Seek is returned for a seek past either end of an MP3 stream.
var errMP3Seek = errors.New("mp3: seek position out of range")

// decodeMP3 starts decoding an MP3 file. A source that cannot seek is a stream, which may start
// partway through a frame. So a stream is read from its first whole layer III frame that the
// next frame's header confirms.
//
// Parameters:
//   - src: the file, which the stream closes.
//
// Returns:
//   - *mp3Stream: the stream.
//   - beep.Format: its format, 16-bit stereo at the file's rate.
//   - error: the failure to read the file's first frame.
func decodeMP3(src io.ReadCloser) (*mp3Stream, beep.Format, error) {
	var from io.Reader = src

	if _, seeks := src.(io.Seeker); !seeks {
		synced, err := syncMP3(src)
		if err != nil {
			return nil, beep.Format{}, fmt.Errorf("mp3: %w", err)
		}

		from = synced
	}

	dec, err := mp3.NewDecoder(from)
	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("mp3: %w", err)
	}

	format := beep.Format{
		SampleRate: beep.SampleRate(dec.SampleRate()), NumChannels: mp3Channels, Precision: mp3SampleBytes,
	}

	return &mp3Stream{closer: src, dec: dec, err: nil, buf: nil, pos: 0}, format, nil
}

// Close closes the file.
//
// Returns:
//   - error: the close failure.
func (s *mp3Stream) Close() error {
	return s.closer.Close() //nolint:wrapcheck // The file's failure passes through as it is.
}

// Err returns the first decode failure.
//
// Returns:
//   - error: the failure, or nil.
func (s *mp3Stream) Err() error {
	return s.err
}

// Len returns the stream's length in frames.
//
// Returns:
//   - int: the length.
func (s *mp3Stream) Len() int {
	return int(s.dec.Length() / mp3FrameBytes)
}

// Position returns the frame position.
//
// Returns:
//   - int: the position.
func (s *mp3Stream) Position() int {
	return s.pos
}

// Seek moves to a frame.
//
// Parameters:
//   - frame: the frame, from 0 up to the length.
//
// Returns:
//   - error: the out-of-range failure for a frame past either end, or the seek failure.
func (s *mp3Stream) Seek(frame int) error {
	if frame < 0 || s.Len() < frame {
		return fmt.Errorf("%w: %d of [0, %d]", errMP3Seek, frame, s.Len())
	}

	_, err := s.dec.Seek(int64(frame)*mp3FrameBytes, io.SeekStart)
	if err != nil {
		return fmt.Errorf("mp3: %w", err)
	}

	s.pos = frame

	return nil
}

// Stream fills samples with decoded frames.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false at the end of the stream or after a failure, once no frame was filled.
func (s *mp3Stream) Stream(samples [][2]float64) (int, bool) {
	if s.err != nil {
		return 0, false
	}

	need := len(samples) * mp3FrameBytes
	if cap(s.buf) < need {
		s.buf = make([]byte, need) //nolint:makezero // Filled by the decoder, not append.
	}

	buf := s.buf[:need]

	read, err := io.ReadFull(s.dec, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		s.err = fmt.Errorf("mp3: %w", err)
	}

	frames := read / mp3FrameBytes

	for i := range samples[:frames] {
		at := i * mp3FrameBytes

		samples[i] = [2]float64{sample16(buf[at:]), sample16(buf[at+mp3SampleBytes:])}
	}

	s.pos += frames

	return frames, frames > 0
}

// sample16 turns a little-endian 16-bit sample into a float from -1 up to 1.
//
// Parameters:
//   - b: the sample's bytes, of which the first two are read.
//
// Returns:
//   - float64: the sample.
func sample16(b []byte) float64 {
	//nolint:gosec // The two bytes are a signed 16-bit sample.
	return float64(int16(binary.LittleEndian.Uint16(b))) / mp3Scale
}

// syncMP3 starts a stream at its first whole MPEG layer III frame. A stream joined partway
// through, such as an internet radio station, starts at any byte. go-mp3 takes the first bytes
// that look like a frame header, and stops for good when they look like a layer I or II header.
// So the stream starts at the first layer III header that a second header confirms, where the
// first one's size says the next frame begins.
//
// A stream that starts with an ID3v2 tag comes back as it is, for go-mp3 to skip the tag. So does
// a stream with no confirmed frame in its first 64 KiB, for go-mp3 to refuse.
//
// Parameters:
//   - src: the stream.
//
// Returns:
//   - [io.Reader]: the stream from its first confirmed frame.
//   - error: the read failure while looking.
func syncMP3(src io.Reader) (io.Reader, error) {
	buf := make([]byte, 0, mp3SyncChunk)
	from := 0

	for len(buf) < mp3SyncWindow {
		read, err := src.Read(buf[len(buf):min(cap(buf), mp3SyncWindow)])

		buf = buf[:len(buf)+read]

		if bytes.HasPrefix(buf, []byte(id3Magic)) {
			return io.MultiReader(bytes.NewReader(buf), src), nil
		}

		at, _, found := header.FindMPEGFrame(buf[from:], nil)
		if found {
			return io.MultiReader(bytes.NewReader(buf[from+at:]), src), nil
		}

		from += at

		switch {
		case errors.Is(err, io.EOF):
			return bytes.NewReader(buf), nil
		case err != nil:
			return nil, fmt.Errorf("read stream: %w", err)
		default:
		}

		if len(buf) == cap(buf) {
			buf = slices.Grow(buf, mp3SyncChunk)
		}
	}

	return io.MultiReader(bytes.NewReader(buf), src), nil
}
