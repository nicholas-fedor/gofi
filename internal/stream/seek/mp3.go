// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/mp3-decoder/container"
	"github.com/nicholas-fedor/mp3-decoder/frame"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Splicing an MPEG audio file of any layer, which has an optional ID3v2 tag and then MPEG audio
// frames. The first frame may hold a Xing or Info header with a table of contents.
const (
	// firstWindow is how much after the tag is searched for the first frame. Encoders put it right
	// after the tag, but some leave a little junk before it.
	firstWindow = 8 << 10
	// syncWindow is how much of a range is searched for its first frame, which is many frames long.
	syncWindow = 16 << 10
	// bitsPerByte turns a bitrate into bytes per second.
	bitsPerByte = 8
)

// mp3 plans an MP3 splice.
//
// The range starts before the offset by as many frames as the first frame's header says. The
// decoder needs them to refill its bit reservoir and filterbanks.
//
// The Xing table of contents, or the first frame's bitrate when the file has none, gives the byte
// for that time. The range starts at the first frame header there that the next header confirms.
//
// Since the plan's start is one frame earlier still, the caller drops at least those frames. The
// first frames after a start decode to silence.
//
// The plan gives no length for the track, since a frame count is only an estimate for many files.
// The length remains what the source's metadata says.
//
// Parameters:
//   - ctx: bounds the fetches of the header.
//   - start: the offset of the MPEG stream, past any ID3v2 tag.
//   - offset: where to start.
//
// Returns:
//   - *Plan: the plan.
//   - error: an unreadable header failure when no frame is found, or the fetch failure.
func (f *file) mp3(ctx context.Context, start int64, offset time.Duration) (*Plan, error) {
	window, err := f.window(ctx, start, firstWindow)
	if err != nil {
		return nil, err
	}

	at, first, ok := frame.Find(window, nil)
	if !ok {
		return nil, fmt.Errorf("%w: no MPEG audio frame", errBadHeader)
	}

	frameTime, _ := audio.FrameTime(int64(first.Samples()), first.SampleRate)
	from := max(offset-time.Duration(first.Preroll())*frameTime, 0)

	stream := start + int64(at)
	byteAt := stream + f.mp3Offset(window[at:], first, stream, from)

	if f.size > 0 {
		byteAt = min(byteAt, f.size-1)
	}

	return &Plan{
		align: mp3Align(first), Codec: audio.CodecMP3, prefix: nil, First: byteAt, Last: -1,
		Start: max(from-frameTime, 0), Length: 0,
	}, nil
}

// mp3Offset returns how far into the MPEG stream the offset lies. It goes by the Xing table of
// contents when the first frame has one, or else by the frame's bitrate.
//
// It is exact for a constant-bitrate file. The table of contents is read against the length the
// Xing frame count gives, whatever count the header declares.
//
// Parameters:
//   - data: the bytes of the first frame onward.
//   - first: the first frame's header.
//   - stream: the offset of the first frame in the file.
//   - offset: where to start.
//
// Returns:
//   - int64: the byte offset from the first frame.
func (f *file) mp3Offset(data []byte, first frame.Header, stream int64, offset time.Duration) int64 {
	info, ok := container.ParseInfo(first, data)
	if ok && info.TOC != nil && info.Frames > 0 {
		total, fits := audio.FrameTime(info.Frames*int64(first.Samples()), first.SampleRate)

		size := info.Bytes
		if size == 0 && f.size > 0 {
			size = f.size - stream
		}

		at, read := info.OffsetAt(float64(offset)/float64(total), size)
		if fits && read {
			return at
		}
	}

	return int64(offset.Seconds() * float64(first.Bitrate) / bitsPerByte)
}

// window returns up to limit bytes at off, fewer when the file ends first.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - off: the offset in the file.
//   - limit: the most bytes.
//
// Returns:
//   - []byte: the bytes.
//   - error: an unreadable header failure past the end of the file, or the fetch failure.
func (f *file) window(ctx context.Context, off int64, limit int) ([]byte, error) {
	if f.size >= 0 {
		limit = int(min(int64(limit), f.size-off))
	}

	if limit <= 0 {
		return nil, fmt.Errorf("%w: no audio after the tag", errBadHeader)
	}

	return f.at(ctx, off, limit)
}

// mp3Align returns the alignment of an MP3 range, which starts the range at its first frame that
// matches the file's first frame and that the next frame's header confirms.
//
// Parameters:
//   - first: the header of the file's first frame.
//
// Returns:
//   - func(io.Reader) (io.Reader, error): the alignment, which fails as an unreadable header when
//     no frame starts within 16 KiB of the range's start.
func mp3Align(first frame.Header) func(io.Reader) (io.Reader, error) {
	return func(body io.Reader) (io.Reader, error) {
		window := make([]byte, 0, syncWindow)[:syncWindow]

		read, err := io.ReadFull(body, window)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read frames: %w", httpx.Redact(err))
		}

		at, _, ok := frame.Find(window[:read], first.SameStream)
		if !ok {
			return nil, fmt.Errorf("%w: no MPEG audio frame at the seek point", errBadHeader)
		}

		return io.MultiReader(bytes.NewReader(window[at:read]), body), nil
	}
}
