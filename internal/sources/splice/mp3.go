// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package splice

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// xing is what a Xing or Info header in an MP3 file's first frame says about the file.
type xing struct {
	// toc is the table of contents: for each percent of the track, the share of the file in
	// 256ths where it starts. Nil when the header has none.
	toc []byte
	// frames is how many frames the file holds, or 0 when the header does not say.
	frames uint32
	// size is the size of the MPEG stream in bytes, or 0 when the header does not say.
	size uint32
}

// The MP3 layout: an optional ID3v2 tag, then MPEG audio frames, the first of which may hold a
// Xing or Info header after its side information.
const (
	// id3Magic starts an ID3v2 tag.
	id3Magic = "ID3"
	// id3HeaderSize is the size of an ID3v2 tag header, and of its optional footer.
	id3HeaderSize = 10
	// id3FlagsAt is the offset of the flags byte in an ID3v2 header.
	id3FlagsAt = 5
	// id3SizeAt is the offset of the four-byte synchsafe tag size in an ID3v2 header.
	id3SizeAt = 6
	// id3FooterFlag marks an ID3v2 tag that ends with a footer.
	id3FooterFlag = 0x10
	// synchsafeBits is how many bits each byte of a synchsafe integer holds.
	synchsafeBits = 7
	// synchsafeMask selects the bits a synchsafe byte holds.
	synchsafeMask = 0x7f
	// mpegHeaderSize is the size of an MPEG audio frame header.
	mpegHeaderSize = 4
	// firstWindow is how much after the tag is searched for the first frame. Encoders put it
	// right after the tag, but some leave a little junk before it.
	firstWindow = 8 << 10
	// syncWindow is how much of a range is searched for its first frame, many frames' worth.
	syncWindow = 16 << 10
	// xingMagic starts the Xing header of a variable-bitrate file.
	xingMagic = "Xing"
	// infoMagic starts the Info header a constant-bitrate file has in the Xing header's place.
	infoMagic = "Info"
	// xingFieldSize is the size of the header's magic, its flags and each of its counts.
	xingFieldSize = 4
	// xingHasFrames flags a frame count in a Xing header.
	xingHasFrames = 0x1
	// xingHasSize flags a stream size in a Xing header.
	xingHasSize = 0x2
	// xingHasTOC flags a table of contents in a Xing header.
	xingHasTOC = 0x4
	// tocSize is the number of entries in a table of contents, one per percent.
	tocSize = 100
	// tocScale is what a table of contents entry counts the file in.
	tocScale = 256
	// tocTop is the highest percent read from a table of contents, just short of the end.
	tocTop = 99.99
	// bytesPerKbit is how many bytes a second of audio takes per kbit/s of bitrate.
	bytesPerKbit = 125
	// mp3Ext is the extension of MP3 files.
	mp3Ext = ".mp3"
	// mp3Name names a spliced MP3 stream.
	mp3Name = "track.mp3"
)

// mp3 plans an MP3 splice. The Xing table of contents, or the first frame's bitrate when the
// file has none, gives the byte for the offset. The range starts at the first frame header
// there that the next header confirms, and the plan starts one frame before the offset, so the
// caller drops that frame, whose bit reservoir lies before the range. The track's length stays
// what the source's metadata says, since a frame count is only an estimate for many files.
//
// Parameters:
//   - ctx: bounds the fetches of the header.
//   - start: the offset of the MPEG stream, past any ID3v2 tag.
//   - offset: where to start.
//
// Returns:
//   - *plan: the plan.
//   - error: [errBadHeader] when no frame is found, or the fetch failure.
func (f *file) mp3(ctx context.Context, start int64, offset time.Duration) (*plan, error) {
	window, err := f.window(ctx, start, firstWindow)
	if err != nil {
		return nil, err
	}

	at, first, ok := findFrame(window, nil)
	if !ok {
		return nil, fmt.Errorf("%w: no MPEG audio frame", errBadHeader)
	}

	stream := start + int64(at)
	byteAt := stream + f.mp3Offset(window[at:], first, stream, offset)

	if f.size > 0 {
		byteAt = min(byteAt, f.size-1)
	}

	frameTime := time.Duration(first.Samples) * time.Second / time.Duration(first.SampleRate)

	return &plan{
		align: mp3Align(first), name: mp3Name, prefix: nil, first: byteAt, last: -1,
		start: max(offset-frameTime, 0), length: 0,
	}, nil
}

// mp3Offset returns how far into the MPEG stream the offset lies: by the Xing table of contents
// when the first frame has one, or else by its bitrate, which is exact for a constant-bitrate
// file.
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
	info, ok := parseXing(frame, first)
	if ok && info.toc != nil && info.frames > 0 {
		total := time.Duration(info.frames) * time.Duration(first.Samples) * time.Second /
			time.Duration(first.SampleRate)

		size := int64(info.size)
		if size == 0 && f.size > 0 {
			size = f.size - stream
		}

		if size > 0 {
			return tocOffset(info.toc, offset, total, size)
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
//   - error: [errBadHeader] past the end of the file, or the fetch failure.
func (f *file) window(ctx context.Context, off int64, limit int) ([]byte, error) {
	if f.size >= 0 {
		limit = int(min(int64(limit), f.size-off))
	}

	if limit <= 0 {
		return nil, fmt.Errorf("%w: no audio after the tag", errBadHeader)
	}

	return f.at(ctx, off, limit)
}

// findFrame finds the first frame in window whose next frame starts where its size says, and,
// when like is given, whose sample rate and frame length in samples match like's. Audio data
// often holds the sync word by chance, so a header alone proves nothing.
//
// Parameters:
//   - window: the bytes to search.
//   - like: the frame the found one must match, or nil.
//
// Returns:
//   - int: the frame's offset in window.
//   - header.MPEGFrame: the frame.
//   - bool: whether a frame was found.
func findFrame(window []byte, like *header.MPEGFrame) (int, header.MPEGFrame, bool) {
	for at := 0; at+mpegHeaderSize <= len(window); at++ {
		frame, ok := header.ParseMPEGFrame(window[at:])
		if !ok || (like != nil && !sameStream(frame, *like)) {
			continue
		}

		next := at + frame.Size

		// A frame that fills the rest of the window is taken alone only for a file of one frame.
		if next+mpegHeaderSize > len(window) {
			if at == 0 && like == nil {
				return at, frame, true
			}

			continue
		}

		second, ok := header.ParseMPEGFrame(window[next:])
		if ok && sameStream(second, frame) {
			return at, frame, true
		}
	}

	return 0, header.MPEGFrame{SampleRate: 0, Size: 0, Kbps: 0, Samples: 0, InfoAt: 0}, false
}

// id3End returns where an ID3v2 tag at the start of a file ends, which is where the audio
// starts.
//
// Parameters:
//   - head: the start of the file.
//
// Returns:
//   - int64: the tag's end, or 0 without a tag.
func id3End(head []byte) int64 {
	if len(head) < id3HeaderSize || !hasAt(head, 0, id3Magic) {
		return 0
	}

	size := int64(0)
	for _, b := range head[id3SizeAt:id3HeaderSize] {
		size = size<<synchsafeBits | int64(b&synchsafeMask)
	}

	end := id3HeaderSize + size
	if head[id3FlagsAt]&id3FooterFlag != 0 {
		end += id3HeaderSize
	}

	return end
}

// mp3Align returns the alignment of an MP3 range: it starts the range at its first frame that
// matches the file's first frame and that the next frame's header confirms.
//
// Parameters:
//   - first: the file's first frame.
//
// Returns:
//   - func(io.Reader) (io.Reader, error): the alignment, which fails with [errBadHeader] when no
//     frame starts within [syncWindow] bytes of the range's start.
func mp3Align(first header.MPEGFrame) func(io.Reader) (io.Reader, error) {
	return func(body io.Reader) (io.Reader, error) {
		window := make([]byte, 0, syncWindow)[:syncWindow]

		read, err := io.ReadFull(body, window)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read frames: %w", httpx.Redact(err))
		}

		at, _, ok := findFrame(window[:read], &first)
		if !ok {
			return nil, fmt.Errorf("%w: no MPEG audio frame at the seek point", errBadHeader)
		}

		return io.MultiReader(bytes.NewReader(window[at:read]), body), nil
	}
}

// parseXing reads the Xing or Info header of an MP3 file's first frame.
//
// Parameters:
//   - frame: the bytes of the frame onward.
//   - first: the frame.
//
// Returns:
//   - xing: what the header says.
//   - bool: whether the frame holds such a header.
func parseXing(frame []byte, first header.MPEGFrame) (xing, bool) {
	at := first.InfoAt
	if !hasAt(frame, at, xingMagic) && !hasAt(frame, at, infoMagic) {
		return xing{toc: nil, frames: 0, size: 0}, false
	}

	// The fields follow the magic in a fixed order, each there only when its flag is set.
	fields := frame[min(at+xingFieldSize, len(frame)):]
	if len(fields) < xingFieldSize {
		return xing{toc: nil, frames: 0, size: 0}, false
	}

	flags := binary.BigEndian.Uint32(fields)

	fields = fields[xingFieldSize:]

	info := xing{toc: nil, frames: 0, size: 0}

	for _, flag := range []uint32{xingHasFrames, xingHasSize} {
		if flags&flag == 0 {
			continue
		}

		if len(fields) < xingFieldSize {
			return info, false
		}

		value := binary.BigEndian.Uint32(fields)

		fields = fields[xingFieldSize:]

		if flag == xingHasFrames {
			info.frames = value
		} else {
			info.size = value
		}
	}

	if flags&xingHasTOC != 0 && len(fields) >= tocSize {
		info.toc = fields[:tocSize]
	}

	return info, true
}

// sameStream reports whether two frames belong to the same stream: the same sample rate and
// the same frame length in samples.
//
// Parameters:
//   - a: one frame.
//   - b: the other.
//
// Returns:
//   - bool: whether they match.
func sameStream(a, b header.MPEGFrame) bool {
	return a.SampleRate == b.SampleRate && a.Samples == b.Samples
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
	pct := min(max(float64(offset)/float64(total)*tocSize, 0), tocTop)
	whole := int(pct)

	from, to := float64(toc[whole]), float64(tocScale)
	if whole+1 < tocSize {
		to = float64(toc[whole+1])
	}

	share := from + (to-from)*(pct-float64(whole))

	return int64(share / tocScale * float64(size))
}
