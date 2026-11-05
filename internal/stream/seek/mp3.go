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

	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// Splicing an MP3 file: an optional ID3v2 tag, then MPEG audio frames, the first of which may
// hold a Xing or Info header with a table of contents.
const (
	// firstWindow is how much after the tag is searched for the first frame. Encoders put it
	// right after the tag, but some leave a little junk before it.
	firstWindow = 8 << 10
	// syncWindow is how much of a range is searched for its first frame, many frames' worth.
	syncWindow = 16 << 10
	// tocScale is what a table of contents entry counts the file in.
	tocScale = 256
	// tocTop is the highest percent read from a table of contents, just short of the end.
	tocTop = 99.99
	// bytesPerKbit is how many bytes a second of audio takes per kbit/s of bitrate.
	bytesPerKbit = 125
)

// mp3 plans an MP3 splice. The Xing table of contents, or the first frame's bitrate when the
// file has none, gives the byte for the offset. The range starts at the first frame header
// there that the next header confirms. The plan starts one frame before the offset, and the
// caller drops that frame, whose bit reservoir lies before the range. The track's length stays
// what the source's metadata says, since a frame count is only an estimate for many files.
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

	at, first, ok := header.FindMPEGFrame(window, nil)
	if !ok {
		return nil, fmt.Errorf("%w: no MPEG audio frame", errBadHeader)
	}

	stream := start + int64(at)
	byteAt := stream + f.mp3Offset(window[at:], first, stream, offset)

	if f.size > 0 {
		byteAt = min(byteAt, f.size-1)
	}

	frameTime := time.Duration(first.Samples) * time.Second / time.Duration(first.SampleRate)

	return &Plan{
		align: mp3Align(first), Codec: media.CodecMP3, prefix: nil, First: byteAt, Last: -1,
		Start: max(offset-frameTime, 0), Length: 0,
	}, nil
}

// mp3Offset returns how far into the MPEG stream the offset lies: by the Xing table of contents
// when the first frame has one, or else by its bitrate, which is exact for a constant-bitrate
// file. The table of contents is read against the length the Xing frame count gives, which
// holds for any count the header can declare.
//
// Parameters:
//   - frame: the bytes of the first frame onward.
//   - first: the first frame.
//   - stream: the offset of the first frame in the file.
//   - offset: where to start.
//
// Returns:
//   - int64: the byte offset from the first frame.
func (f *file) mp3Offset(frame []byte, first header.MPEGFrame, stream int64, offset time.Duration) int64 {
	info, ok := first.Xing(frame)
	if ok && info.TOC != nil && info.Frames > 0 {
		total, fits := ticksAt(int(info.Frames)*first.Samples, int(time.Second), first.SampleRate)

		size := int64(info.Size)
		if size == 0 && f.size > 0 {
			size = f.size - stream
		}

		if fits && size > 0 {
			return tocOffset(info.TOC, offset, total, size)
		}
	}

	return int64(offset.Seconds() * float64(first.Kbps*bytesPerKbit))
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

// mp3Align returns the alignment of an MP3 range: it starts the range at its first frame that
// matches the file's first frame and that the next frame's header confirms.
//
// Parameters:
//   - first: the file's first frame.
//
// Returns:
//   - func(io.Reader) (io.Reader, error): the alignment, which fails as an unreadable header when
//     no frame starts within 16 KiB of the range's start.
func mp3Align(first header.MPEGFrame) func(io.Reader) (io.Reader, error) {
	return func(body io.Reader) (io.Reader, error) {
		window := make([]byte, 0, syncWindow)[:syncWindow]

		read, err := io.ReadFull(body, window)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read frames: %w", httpx.Redact(err))
		}

		at, _, ok := header.FindMPEGFrame(window[:read], &first)
		if !ok {
			return nil, fmt.Errorf("%w: no MPEG audio frame at the seek point", errBadHeader)
		}

		return io.MultiReader(bytes.NewReader(window[at:read]), body), nil
	}
}

// tocOffset reads a Xing table of contents: where in the stream the offset lies, interpolated
// between the entries of the percents on either side.
//
// Parameters:
//   - toc: the table.
//   - offset: where to start.
//   - total: the track's length.
//   - size: the stream's size in bytes.
//
// Returns:
//   - int64: the byte offset from the first frame.
func tocOffset(toc []byte, offset, total time.Duration, size int64) int64 {
	pct := min(max(float64(offset)/float64(total)*float64(len(toc)), 0), tocTop)
	whole := int(pct)

	from, to := float64(toc[whole]), float64(tocScale)
	if whole+1 < len(toc) {
		to = float64(toc[whole+1])
	}

	share := from + (to-from)*(pct-float64(whole))

	return int64(share / tocScale * float64(size))
}
