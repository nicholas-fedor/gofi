// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/mp3-decoder"
)

// mp3Stream plays an MPEG audio file or stream of any layer through package mp3.
type mp3Stream struct {
	// ctx is the context the stream was opened for, which bounds its seeks. The context lasts as
	// long as the stream plays.
	ctx context.Context //nolint:containedctx // beep's Seek takes no context.
	// closer closes the source.
	closer io.Closer
	// dec decodes the source.
	dec *mp3.Decoder
	// err is the first read failure.
	err error
}

// mp3Precision is the number of bytes a sample's precision takes, which is 24 bits, the precision
// the decoder is measured against.
const mp3Precision = 3

// decodeMP3 starts decoding an MPEG audio file or stream of any layer, such as an MP3 or MP2 file.
//
// A source that can seek is a file. Its length is known, and it can seek to any sample.
//
// Any other source is a stream. It may start partway through a frame, such as when joining an
// internet radio station. It starts at its first frame that the header after it confirms, and the
// frames whose audio began before the join give silence.
//
// Parameters:
//   - ctx: bounds the search for the first frame, and the stream's seeks for as long as it plays.
//   - src: the source, which the stream closes.
//
// Returns:
//   - *mp3Stream: the stream.
//   - beep.Format: its format.
//   - error: the failure to find or read the first frame.
func decodeMP3(ctx context.Context, src io.ReadCloser) (*mp3Stream, beep.Format, error) {
	var (
		dec *mp3.Decoder
		err error
	)

	if file, seeks := src.(io.ReadSeeker); seeks {
		dec, err = mp3.Open(ctx, file)
	} else {
		dec, err = mp3.OpenStream(ctx, src)
	}

	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("mp3: %w", err)
	}

	info := dec.Info()
	format := beep.Format{
		SampleRate: beep.SampleRate(info.SampleRate), NumChannels: info.Channels, Precision: mp3Precision,
	}

	return &mp3Stream{ctx: ctx, closer: src, dec: dec, err: nil}, format, nil
}

// Close closes the source.
//
// Returns:
//   - error: the close failure.
func (s *mp3Stream) Close() error {
	return s.closer.Close() //nolint:wrapcheck // The file's failure passes through as it is.
}

// Err returns the first read failure.
//
// Returns:
//   - error: the failure, or nil.
func (s *mp3Stream) Err() error {
	return s.err
}

// Len returns the stream's length in frames.
//
// Returns:
//   - int: the length, or 0 for a stream whose length is unknown.
func (s *mp3Stream) Len() int {
	length, known := s.dec.Len()
	if !known {
		return 0
	}

	return int(length)
}

// Position returns the frame position.
//
// Returns:
//   - int: the position.
func (s *mp3Stream) Position() int {
	return int(s.dec.Position())
}

// Seek moves to a frame.
//
// Parameters:
//   - target: the frame, from 0 up to the length.
//
// Returns:
//   - error: the failure for a stream that cannot seek or a frame past either end, or the read
//     failure.
func (s *mp3Stream) Seek(target int) error {
	err := s.dec.Seek(s.ctx, int64(target))
	if err != nil {
		return fmt.Errorf("mp3: %w", err)
	}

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

	read, err := s.dec.Read(samples)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = fmt.Errorf("mp3: %w", err)
	}

	return read, read > 0
}
