// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

// flacFrames reads the frames of a FLAC file or stream in order and passes over the damaged ones.
//
// It keeps the bytes of the frame it parses. After a damaged frame, it looks for the next one from
// the damaged frame's second byte on, much as libFLAC does, since the damage may be in what says how
// long the frame is.
type flacFrames struct {
	// src is the audio.
	src io.Reader
	// seeker moves src, or is nil for a stream that cannot seek.
	seeker io.Seeker
	// err is the failure or the end that src last returned, or nil.
	err error
	// info describes the audio.
	info *meta.StreamInfo
	// buf holds the bytes read from src, of which the ones before off are done with.
	buf []byte
	// off is where the next frame starts in buf.
	off int
	// at is the offset in the file of the start of buf.
	at int64
	// start is the offset in the file of the first frame.
	start int64
	// origin is the sample the first frame starts at. It is past 0 for audio that starts partway
	// through a track, such as a stream after a seek.
	origin int64
	// lost is the sample after the last one of the damaged frames passed over whose header still
	// reads, or 0.
	lost int64
}

// flacFrame is an intact frame.
type flacFrame struct {
	*frame.Frame

	// first is the frame's first sample.
	first int64
	// offset is where the frame starts in the file.
	offset int64
	// resynced reports whether damage was passed over to reach the frame.
	resynced bool
}

// Reading FLAC frames.
const (
	// flacChunk is how many bytes are read from the source at a time.
	flacChunk = 32 << 10
	// flacHeaderLimit is more than the bytes a frame's header takes.
	flacHeaderLimit = 32
	// flacSyncSize is the size of a frame's sync code with its two flag bits.
	flacSyncSize = 2
	// flacSyncByte is the first byte of a sync code.
	flacSyncByte = 0xff
	// flacSyncMask selects the bits of the second byte that belong to the sync code.
	flacSyncMask = 0xfe
	// flacSyncRest is the second byte of a sync code under the mask.
	flacSyncRest = 0xf8
	// flacSeekSpan is how close to its target a seek searches before it reads frame by frame.
	flacSeekSpan = 64 << 10
)

// Errors about a damaged FLAC frame.
var (
	errFlacFrameKind  = errors.New("the frame does not match the stream")
	errFlacFramePanic = errors.New("the frame's parser panicked")
)

// openFlacFrames reads a FLAC file's metadata up to its first frame.
//
// Parameters:
//   - src: the audio, which can seek when it implements [io.Seeker].
//
// Returns:
//   - *flacFrames: the frames.
//   - error: the failure of the metadata.
func openFlacFrames(src io.Reader) (*flacFrames, error) {
	// The flac package reads through this same reader rather than one of its own, so what it leaves
	// buffered is the start of the audio.
	buffered := bufio.NewReader(src)

	point := flacPoint(buffered)

	stream, err := flac.New(buffered)
	if err != nil {
		return nil, fmt.Errorf("read metadata: %w", err)
	}

	frames := &flacFrames{
		src: buffered, seeker: nil, err: nil, info: stream.Info, buf: nil, off: 0, at: 0, start: 0, origin: 0,
		lost: 0,
	}

	seeker, seeks := src.(io.Seeker)
	if !seeks {
		frames.origin = frames.begins(point)

		return frames, nil
	}

	read, err := seeker.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, fmt.Errorf("find the first frame: %w", err)
	}

	frames.src, frames.seeker, frames.start = src, seeker, read-int64(buffered.Buffered())

	err = frames.moveTo(frames.start)
	if err != nil {
		return nil, err
	}

	frames.origin = frames.begins(point)

	return frames, nil
}

// begins reads the header of the next frame and leaves its bytes in place.
//
// Parameters:
//   - fallback: the sample the frame starts at when its header does not read.
//
// Returns:
//   - int64: the first sample of the frame.
func (f *flacFrames) begins(fallback int64) int64 {
	header, err := frame.New(&flacCursor{frames: f, read: 0, limit: flacHeaderLimit})
	if err != nil {
		return fallback
	}

	return f.first(header)
}

// fill reads until the buffer has enough bytes of the next frame, or the source ends.
//
// Parameters:
//   - need: how many bytes.
//
// Returns:
//   - []byte: the bytes from the next frame's start on, fewer than asked for at the source's end.
func (f *flacFrames) fill(need int) []byte {
	for len(f.buf)-f.off < need && f.err == nil {
		if f.off > 0 {
			kept := copy(f.buf, f.buf[f.off:])

			f.at += int64(f.off)

			f.buf, f.off = f.buf[:kept], 0
		}

		held := len(f.buf)

		if cap(f.buf)-held < flacChunk {
			f.buf = append(make([]byte, 0, 2*held+flacChunk), f.buf...)
		}

		var read int

		read, f.err = f.src.Read(f.buf[held : held+flacChunk])

		f.buf = f.buf[:held+read]
	}

	return f.buf[f.off:]
}

// first returns the first sample of a frame.
//
// In a stream with a fixed block size, a frame gives its number instead. The number counts blocks of
// the stream's size, since the last frame may be shorter.
//
// Parameters:
//   - parsed: the frame.
//
// Returns:
//   - int64: the sample.
func (f *flacFrames) first(parsed *frame.Frame) int64 {
	if parsed.HasFixedBlockSize {
		return int64(parsed.Num) * int64(f.info.BlockSizeMax) //nolint:gosec // The number has 36 bits.
	}

	return int64(parsed.Num) //nolint:gosec // The number has 36 bits.
}

// follows reports whether a frame found after damage can belong where it was found, which is from a
// sample on and before the end of the audio.
//
// Parameters:
//   - parsed: the frame.
//   - from: the sample.
//
// Returns:
//   - bool: whether it can.
func (f *flacFrames) follows(parsed *frame.Frame, from int64) bool {
	first, length := f.first(parsed), f.length()

	return first >= from && (length == 0 || first < length)
}

// length returns how many samples the audio has.
//
// Returns:
//   - int64: the samples, or 0 when the file does not say.
func (f *flacFrames) length() int64 {
	return int64(f.info.NSamples) //nolint:gosec // The count has 36 bits.
}

// moveTo moves the source to an offset, where the next frame is looked for.
//
// Parameters:
//   - offset: the offset in the file.
//
// Returns:
//   - error: the source's failure.
func (f *flacFrames) moveTo(offset int64) error {
	_, err := f.seeker.Seek(offset, io.SeekStart)
	if err != nil {
		return fmt.Errorf("move to a frame: %w", err)
	}

	f.buf, f.off, f.at, f.err = f.buf[:0], 0, offset, nil

	return nil
}

// next returns the next intact frame.
//
// Parameters:
//   - from: the sample the next frame starts at when none is lost. After damage, a frame counts only
//     from this sample on.
//   - synced: whether a frame starts at the next byte, unless it is damaged.
//
// Returns:
//   - *flacFrame: the frame.
//   - error: a bare [io.EOF] when no intact frame is left, or the source's failure.
func (f *flacFrames) next(from int64, synced bool) (*flacFrame, error) {
	f.lost = 0

	for resynced := !synced; ; resynced = true {
		if resynced && !f.sync() {
			return nil, f.err
		}

		offset := f.at + int64(f.off)

		parsed, size, err := f.parse(from)
		if err == nil && (!resynced || f.follows(parsed, from)) {
			f.off += size

			return &flacFrame{Frame: parsed, first: f.first(parsed), offset: offset, resynced: resynced}, nil
		}

		if f.err != nil && (!errors.Is(f.err, io.EOF) || f.off >= len(f.buf)) {
			return nil, f.err
		}

		// The search goes on from the byte after this frame's first one.
		f.off++
	}
}

// parse parses the frame at the start of the unread bytes and leaves them in place.
//
// Parameters:
//   - from: the sample the frame starts at or after when it is damaged but its header reads.
//
// Returns:
//   - parsed: the frame with its samples.
//   - size: how many bytes the frame takes.
//   - err: why the bytes are no intact frame of this stream.
//
//nolint:nonamedreturns // The deferred recover sets the error.
func (f *flacFrames) parse(from int64) (parsed *frame.Frame, size int, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			parsed, size, err = nil, 0, fmt.Errorf("%w: %v", errFlacFramePanic, cause)
		}
	}()

	cursor := &flacCursor{frames: f, read: 0, limit: flacHeaderLimit}

	parsed, err = frame.New(cursor)
	if err != nil {
		return nil, 0, fmt.Errorf("frame header: %w", err)
	}

	// A header may leave the sample size to the stream's metadata.
	if parsed.BitsPerSample == 0 {
		parsed.BitsPerSample = f.info.BitsPerSample
	}

	matches := parsed.Channels.Count() == int(f.info.NChannels) && parsed.BitsPerSample == f.info.BitsPerSample
	if !matches || parsed.BlockSize == 0 {
		return nil, 0, errFlacFrameKind
	}

	// Encoded samples take less room than plain ones. A parse that reads twice their size is lost in
	// damage.
	cursor.limit += 2 * int(parsed.BlockSize) * int(f.info.NChannels) * (int(parsed.BitsPerSample)/8 + 1)

	err = parsed.Parse()
	if err != nil {
		if f.follows(parsed, from) {
			f.lost = max(f.lost, f.first(parsed)+int64(parsed.BlockSize))
		}

		return nil, 0, fmt.Errorf("frame: %w", err)
	}

	return parsed, cursor.read, nil
}

// seek moves to an intact frame at or before a sample, or to the first frame.
//
// It halves the part of the file the sample can be in until 64 KiB are left. It ignores the
// file's seek table, which an editor may have left out of date.
//
// Parameters:
//   - target: the sample.
//
// Returns:
//   - int64: the sample the next frame starts at.
//   - error: the source's failure.
func (f *flacFrames) seek(target int64) (int64, error) {
	size, err := f.seeker.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, fmt.Errorf("find the end: %w", err)
	}

	low, high, first := f.start, size, f.origin

	for high-low > flacSeekSpan {
		middle := low + (high-low)/2 //nolint:mnd // The middle.

		err = f.moveTo(middle)
		if err != nil {
			return 0, err
		}

		found, err := f.next(first, false)

		switch {
		case err != nil && !errors.Is(err, io.EOF):
			return 0, err
		case err == nil && found.first <= target:
			low, first = found.offset, found.first
		default:
			high = middle
		}
	}

	return first, f.moveTo(low)
}

// sync moves to the next sync code, which may start a frame.
//
// Returns:
//   - bool: false when the source ended or failed first.
func (f *flacFrames) sync() bool {
	for {
		held := f.fill(flacSyncSize)
		if len(held) < flacSyncSize {
			f.off = len(f.buf)

			return false
		}

		found := bytes.IndexByte(held[:len(held)-1], flacSyncByte)
		if found < 0 {
			// The last byte may start a sync code.
			f.off = len(f.buf) - 1

			continue
		}

		f.off += found

		if held[found+1]&flacSyncMask == flacSyncRest {
			return true
		}

		f.off++
	}
}
