// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// cut is where a stream started partway through a file begins: the file's header, then its
// bytes from a point a decoder can start at.
type cut struct {
	// header is the file's header, which goes first, or nil to read the file from its start.
	header []byte
	// pos is the byte the rest of the stream starts at.
	pos int64
	// start is the time that byte starts at.
	start time.Duration
}

// spliced is a header followed by the rest of a stream, closed through the rest.
type spliced struct {
	io.Reader
	io.Closer
}

// Seeking.
const (
	// headBytes is how much of a file's start is read for its index. YouTube's files keep
	// their index there, after a header of a few hundred bytes.
	headBytes = 64 << 10
	// cuesBytes is the most bytes of a WebM file's Cues read from where its SeekHead says.
	cuesBytes = 1 << 20
)

// OpenAt starts a video's audio partway through. yt-dlp's format details carry no index, so
// gofi reads the start of the file itself: a WebM file's Cues, or a fragmented MP4 file's sidx,
// name the Cluster or fragment a decoder can start at, and the stream is the file's header
// followed by the file from there, with [sources.Stream.Start] at that point's time. The
// [sources.Registry] decodes and drops the rest of the way to offset. A file without an index
// reads from its start, and so does the yt-dlp download a stream falls back to for a live stream
// or when YouTube refuses its head or the cut, both decoded and dropped up to offset. gofi
// fetches the head and the cut without cookies, whether or not the source reads them.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - offset: where to start.
//
// Returns:
//   - *sources.Stream: the audio, read ahead, starting at or before offset.
//   - error: [ErrBadRef], or the resolve or start failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*sources.Stream, error) {
	file, err := s.resolve(ctx, ref, audioFormat)
	if err != nil {
		return nil, err
	}

	if !file.fetchable() {
		return s.openPipe(ctx, ref, file)
	}

	head, err := s.fetch(ctx, file, 0, headBytes)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("open %s: %w", ref, context.Cause(ctx))
		}

		return s.openPipe(ctx, ref, file)
	}

	found := s.findCut(ctx, file, head, offset)
	body := newRangedReader(ctx, s, ref, file, found.pos)

	err = body.request()
	if err != nil {
		_ = body.Close()

		if ctx.Err() != nil {
			return nil, fmt.Errorf("open %s: %w", ref, context.Cause(ctx))
		}

		return s.openPipe(ctx, ref, file)
	}

	stream := io.ReadCloser(body)

	if len(found.header) > 0 {
		stream = spliced{Reader: io.MultiReader(bytes.NewReader(found.header), body), Closer: body}
	}

	return &sources.Stream{
		Body: httpx.NewReadAhead(stream, 0), Redial: nil, Name: file.name(), Start: found.start,
		Length: file.duration,
	}, nil
}

// findCut finds where to start a file to reach offset: the last cue point or fragment at or
// before it.
//
// Parameters:
//   - ctx: bounds the read of Cues that lie past the head.
//   - file: the media.
//   - head: the file's first bytes.
//   - offset: where playback is to start.
//
// Returns:
//   - cut: the header and the point to start at, or the file's start when it has no index.
func (s *Source) findCut(ctx context.Context, file *media, head []byte, offset time.Duration) cut {
	whole := cut{header: nil, pos: 0, start: 0}

	if index, ok := parseMP4(head); ok {
		return pick(index.frags, head[:index.header], offset, whole)
	}

	index, ok := parseWebM(head)
	if !ok {
		return whole
	}

	if len(index.cues) == 0 && index.cuesAt >= 0 {
		// The Cues lie past the head, such as at the end of a file made for download rather than
		// for streaming.
		cues, err := s.fetch(ctx, file, int64(index.segment+index.cuesAt), cuesBytes)
		if err == nil {
			index.cues = cuesAt(cues, index.segment, index.scale)
		}
	}

	return pick(index.cues, index.header(head), offset, whole)
}

// cuesAt reads the Cues element at the start of some bytes.
//
// Parameters:
//   - data: the bytes from where the SeekHead says the Cues start.
//   - segment: where the Segment's data starts in the file.
//   - scale: the timestamp tick in nanoseconds.
//
// Returns:
//   - []cuePoint: the cue points, or nil when no whole Cues element starts there.
func cuesAt(data []byte, segment, scale int) []cuePoint {
	element, found := readElement(data, 0)
	if !found || element.id != idCues || element.size < 0 || element.size > len(data)-element.data {
		return nil
	}

	return readCues(data[element.data:element.data+element.size], segment, scale)
}

// pick returns the cut at the last point at or before offset.
//
// Parameters:
//   - points: the points a decoder can start at, in time order.
//   - header: the file's header.
//   - offset: where playback is to start.
//   - whole: the cut that reads the file from its start, for no point before offset.
//
// Returns:
//   - cut: the cut.
func pick(points []cuePoint, header []byte, offset time.Duration, whole cut) cut {
	found := whole

	for _, point := range points {
		if point.at > offset {
			break
		}

		found = cut{header: header, pos: point.pos, start: point.at}
	}

	if found.pos == 0 {
		return whole
	}

	return found
}

// fetch reads up to n bytes of the media from byte first.
//
// Parameters:
//   - ctx: bounds the request.
//   - file: the media.
//   - first: the first byte.
//   - limit: the most bytes to read.
//
// Returns:
//   - []byte: the bytes, fewer than limit at the end of the file.
//   - error: the request or read failure.
func (s *Source) fetch(ctx context.Context, file *media, first, limit int64) ([]byte, error) {
	last := first + limit - 1
	if file.size >= 0 {
		last = min(last, file.size-1)
	}

	resp, err := s.getRange(ctx, file, first, last)
	if err != nil {
		return nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusPartialContent {
		_, err = httpx.Partial(resp, first)
		if err != nil {
			return nil, fmt.Errorf("read audio: %w", err)
		}
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, fmt.Errorf("read audio: %w", redact(err))
	}

	return data, nil
}
