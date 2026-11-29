// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/mp3-decoder/container"
	"github.com/nicholas-fedor/mp3-decoder/frame"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Fetcher reads byte ranges of one remote file.
type Fetcher interface {
	// Fetch asks for bytes first through last of the file, or through its end when last is
	// negative. It returns a response with a 2xx status, whose body the caller closes. A server
	// that ignores the Range header answers 200 with the whole file.
	Fetch(ctx context.Context, first, last int64) (*http.Response, error)
}

// file is a remote file whose header is being read.
type file struct {
	// fetcher reads the file's byte ranges.
	fetcher Fetcher
	// contentType is the media type the server sent with the file's start.
	contentType string
	// head is the start of the file.
	head []byte
	// size is the file's size in bytes, or -1 when the server does not give it.
	size int64
	// fetches is how many more reads of the header may go to the server.
	fetches int
}

// Plan is where to open a file partway through and what goes in front of it, as [Find] works it
// out. A source opens the file from First and reads it through [Plan.Splice].
type Plan struct {
	// align moves the range's start to where a decoder can begin, or is nil when the range
	// starts there already.
	align func(r io.Reader) (io.Reader, error)
	// prefix is the header that goes in front of the range.
	prefix []byte
	// Codec is the format of the spliced stream.
	Codec audio.Codec
	// First is the range's first byte in the file.
	First int64
	// Last is the range's last byte, or -1 for the end of the file.
	Last int64
	// Start is where the range's audio starts in the track.
	Start time.Duration
	// Length is the whole track's length, or 0 when the header does not say.
	Length time.Duration
}

// Reading the header.
const (
	// headSize is how much of the file's start is fetched first, which holds the header of
	// most files.
	headSize = 64 << 10
	// windowSize is the least fetched for a part of the header past the head.
	windowSize = 4 << 10
	// maxFetches is how many more fetches the header may take, so a file whose header is
	// scattered cannot keep the seek waiting.
	maxFetches = 8
	// maxHeader is the most bytes one part of a header may hold, such as a FLAC SEEKTABLE.
	maxHeader = 1 << 20
)

var (
	// ErrUnspliceable is returned for a file that cannot be opened partway through by byte
	// ranges, because of its codec or its layout. The file is never an MP3, so a source may open
	// it at a time offset through a server that transcodes it instead.
	ErrUnspliceable = errors.New("the file cannot be opened partway through by byte ranges")
	// errBadHeader is returned for a header that is truncated or does not parse.
	errBadHeader = errors.New("unreadable audio header")
)

// Open opens a remote file partway through, at offset or at the nearest point before it that the
// file allows.
//
// Parameters:
//   - ctx: bounds the fetches, and the stream for as long as it plays.
//   - fetcher: reads the file's byte ranges.
//   - offset: where to start in the track.
//
// Returns:
//   - *audio.Stream: the stream, read ahead, with where it starts and the track's length.
//   - error: an error wrapping [audio.ErrNotSeekable] and [ErrUnspliceable] for a file byte
//     ranges cannot open, or [audio.ErrNotSeekable] and [httpx.ErrNoRanges] for a server that
//     does not send ranges, or the fetch failure.
func Open(ctx context.Context, fetcher Fetcher, offset time.Duration) (*audio.Stream, error) {
	cut, err := Find(ctx, fetcher, offset)
	if err != nil {
		return nil, notSeekable(err)
	}

	stream, err := openPlan(ctx, fetcher, cut)
	if err != nil {
		return nil, notSeekable(err)
	}

	return stream, nil
}

// OpenAt opens a remote file partway through by byte ranges, as [Open] does, and has the server
// transcode a file that byte ranges cannot open.
//
// MP3, FLAC and WAV files are read from the byte where the offset lies, as they are. Any other
// file is opened through transcode, from offset.
//
// Parameters:
//   - ctx: bounds the fetches, and the stream for as long as it plays.
//   - fetcher: reads the file's byte ranges.
//   - offset: where to start in the track.
//   - transcode: opens the track transcoded from an offset, as the source's server sends it.
//
// Returns:
//   - *audio.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [audio.ErrNotSeekable] for a server that sends no byte ranges,
//     the failure of transcode, or the fetch failure, wrapped with the offset.
func OpenAt(
	ctx context.Context, fetcher Fetcher, offset time.Duration,
	transcode func(ctx context.Context, offset time.Duration) (*audio.Stream, error),
) (*audio.Stream, error) {
	stream, err := Open(ctx, fetcher, offset)

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(err, ErrUnspliceable):
		return transcode(ctx, offset)
	case errors.Is(err, audio.ErrNotSeekable):
		return nil, err
	default:
		return nil, fmt.Errorf("open at %s: %w", offset, err)
	}
}

// Find works out where to open a remote file partway through, at offset or at the nearest point
// before it that the file allows. The format its header names decides where. WAV, FLAC and MP3
// open as the package describes. WebM and fragmented MP4 open at the last Cluster or fragment
// their index names at or before offset. A WebM or MP4 file whose index names no point before
// offset opens from its start.
//
// Parameters:
//   - ctx: bounds the fetches of the header.
//   - fetcher: reads the file's byte ranges.
//   - offset: where to start in the track.
//
// Returns:
//   - *Plan: the plan.
//   - error: [ErrUnspliceable], [httpx.ErrNoRanges] for a server that does not send ranges, or
//     the fetch failure.
func Find(ctx context.Context, fetcher Fetcher, offset time.Duration) (*Plan, error) {
	remote, err := readHead(ctx, fetcher)
	if err != nil {
		return nil, err
	}

	return remote.plan(ctx, max(offset, 0))
}

// notSeekable marks a failure that keeps a file from opening partway through by byte ranges as
// [audio.ErrNotSeekable].
//
// Such a failure is a file whose codec or layout byte ranges cannot splice, or a server that
// sends no ranges.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: err wrapped with [audio.ErrNotSeekable] when it matches [ErrUnspliceable] or
//     [httpx.ErrNoRanges], and err itself otherwise.
func notSeekable(err error) error {
	if errors.Is(err, ErrUnspliceable) || errors.Is(err, httpx.ErrNoRanges) {
		return fmt.Errorf("%w: %w", audio.ErrNotSeekable, err)
	}

	return err
}

// at returns the count bytes at off, from the head or from a fetch of their own.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - off: the offset in the file.
//   - count: how many bytes.
//
// Returns:
//   - []byte: the bytes.
//   - error: an unreadable header failure for bytes past the end of the file or a header that
//     takes too many fetches, or the fetch failure.
func (f *file) at(ctx context.Context, off int64, count int) ([]byte, error) {
	end := off + int64(count)

	switch {
	case off < 0 || count < 0 || count > maxHeader:
		return nil, fmt.Errorf("%w: header field out of range", errBadHeader)
	case end <= int64(len(f.head)):
		return f.head[off:end], nil
	case f.size >= 0 && end > f.size:
		return nil, fmt.Errorf("%w: header runs past the end of the file", errBadHeader)
	case f.fetches == 0:
		return nil, fmt.Errorf("%w: header spread over too much of the file", errBadHeader)
	default:
		f.fetches--

		return f.fetch(ctx, off, count)
	}
}

// fetch reads the count bytes at off with a range of their own.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - off: the offset in the file.
//   - count: how many bytes.
//
// Returns:
//   - []byte: the bytes.
//   - error: [httpx.ErrNoRanges], or the fetch failure.
func (f *file) fetch(ctx context.Context, off int64, count int) ([]byte, error) {
	resp, err := f.fetcher.Fetch(ctx, off, off+int64(max(count, windowSize))-1)
	if err != nil {
		return nil, fmt.Errorf("fetch header: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	_, err = httpx.Partial(resp, off)
	if err != nil {
		return nil, fmt.Errorf("fetch header: %w", err)
	}

	buf := make([]byte, 0, count)[:count]

	_, err = io.ReadFull(resp.Body, buf)
	if err != nil {
		return nil, fmt.Errorf("read header: %w", httpx.Redact(err))
	}

	return buf, nil
}

// openPlan fetches a plan's range and puts its header in front.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - fetcher: reads the file's byte ranges.
//   - cut: the plan.
//
// Returns:
//   - *audio.Stream: the stream, read ahead.
//   - error: [httpx.ErrNoRanges], or the fetch or alignment failure.
func openPlan(ctx context.Context, fetcher Fetcher, cut *Plan) (*audio.Stream, error) {
	resp, err := fetcher.Fetch(ctx, cut.First, cut.Last)
	if err != nil {
		return nil, fmt.Errorf("fetch audio: %w", err)
	}

	_, err = httpx.Partial(resp, cut.First)
	if err != nil {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("fetch audio: %w", err)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return fetcher.Fetch(ctx, first, cut.Last)
	}
	resume := readahead.Resume{Refetch: refetch, Start: cut.First}

	body, err := readahead.OpenShaped(ctx, resp.Body, resume, readahead.LimitFor(cut.Codec), cut.Splice)
	if err != nil {
		return nil, err //nolint:wrapcheck // The splice's own alignment failure says what failed.
	}

	return &audio.Stream{
		Body: body, Redial: nil, Live: nil, Codec: cut.Codec, Path: "", Start: cut.Start, Length: cut.Length,
	}, nil
}

// plan works out where to splice the file for offset, by the codec its header names.
//
// Parameters:
//   - ctx: bounds the fetches of the header.
//   - offset: where to start in the track.
//
// Returns:
//   - *Plan: the plan.
//   - error: [ErrUnspliceable] for a codec that cannot be spliced, or the header failure.
func (f *file) plan(ctx context.Context, offset time.Duration) (*Plan, error) {
	if hasAt(f.head, 0, riffMagic) && hasAt(f.head, riffFormAt, waveMagic) {
		return f.wav(ctx, offset)
	}

	indexed, ok := f.indexed(ctx, offset)
	if ok {
		return indexed, nil
	}

	start := int64(container.ID3v2Size(f.head))

	magic, err := f.at(ctx, start, len(flacMagic))
	if err != nil {
		return nil, err
	}

	if string(magic) == flacMagic {
		return f.flac(ctx, start+int64(len(flacMagic)), offset)
	}

	_, isFrame := frame.Parse(magic)
	if isFrame || audio.CodecForMIME(f.contentType) == audio.CodecMP3 {
		return f.mp3(ctx, start, offset)
	}

	return nil, fmt.Errorf("%w: %q", ErrUnspliceable, f.contentType)
}

// readHead fetches the start of a file, which also shows whether its server sends ranges.
//
// Parameters:
//   - ctx: bounds the fetch.
//   - fetcher: reads the file's byte ranges.
//
// Returns:
//   - *file: the file, with its head and size.
//   - error: [httpx.ErrNoRanges], or the fetch failure.
func readHead(ctx context.Context, fetcher Fetcher) (*file, error) {
	resp, err := fetcher.Fetch(ctx, 0, headSize-1)
	if err != nil {
		return nil, fmt.Errorf("fetch header: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	size, err := httpx.Partial(resp, 0)
	if err != nil {
		return nil, fmt.Errorf("fetch header: %w", err)
	}

	head, err := io.ReadAll(io.LimitReader(resp.Body, headSize))
	if err != nil {
		return nil, fmt.Errorf("read header: %w", httpx.Redact(err))
	}

	return &file{
		fetcher: fetcher, contentType: resp.Header.Get("Content-Type"), head: head, size: size,
		fetches: maxFetches,
	}, nil
}

// hasAt reports whether b holds text at off.
//
// Parameters:
//   - b: the bytes.
//   - off: the offset.
//   - text: the text.
//
// Returns:
//   - bool: whether the bytes at off are text.
func hasAt(b []byte, off int, text string) bool {
	return len(b) >= off+len(text) && string(b[off:off+len(text)]) == text
}

// Splice reads a range's resumed body as a decoder needs it: the header in front, then the range
// from where a decoder can begin.
//
// Parameters:
//   - resumed: the range's body.
//
// Returns:
//   - [io.Reader]: the spliced audio.
//   - error: the alignment failure.
func (p *Plan) Splice(resumed io.Reader) (io.Reader, error) {
	body := resumed

	if p.align != nil {
		aligned, err := p.align(resumed)
		if err != nil {
			return nil, err
		}

		body = aligned
	}

	return io.MultiReader(bytes.NewReader(p.prefix), body), nil
}
