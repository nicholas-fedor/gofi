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

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/cues"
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
// followed by the file from there, with [media.Stream.Start] at that point's time. The
// [sources.Registry] decodes and drops the rest of the way to offset. A file without an index
// reads from its start, and so does the yt-dlp download a stream falls back to for a live stream
// or when YouTube refuses its head or the cut, both decoded and dropped up to offset. gofi
// fetches the head and the cut without cookies, whether or not the source reads them. The format
// comes from the cache while its URL is fresh, so a seek soon after an open runs no yt-dlp, and
// a video marked unavailable fails at once.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - offset: where to start.
//
// Returns:
//   - *media.Stream: the audio, read ahead, starting at or before offset.
//   - error: [ErrBadRef], [ytdlp.ErrUnavailable], or the resolve or start failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error) {
	return s.play(ctx, ref, func(file *resolvedAudio) (*media.Stream, error) {
		head, err := s.fetch(ctx, file, 0, headBytes)
		if err != nil {
			return nil, err
		}

		found := s.findCut(ctx, file, head, offset)
		body := newRangedReader(ctx, s, ref, file, found.pos)

		err = body.request()
		if err != nil {
			_ = body.Close()

			return nil, err
		}

		stream := io.ReadCloser(body)

		if len(found.header) > 0 {
			stream = spliced{Reader: io.MultiReader(bytes.NewReader(found.header), body), Closer: body}
		}

		return &media.Stream{
			Body: readahead.New(stream, 0), Redial: nil, Live: nil, Codec: file.codec(), Path: "", Start: found.start,
			Length: file.duration,
		}, nil
	})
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
func (s *Source) findCut(ctx context.Context, file *resolvedAudio, head []byte, offset time.Duration) cut {
	whole := cut{header: nil, pos: 0, start: 0}

	index, ok := cues.Read(head)
	if !ok {
		return whole
	}

	if at := index.CuesAt(); at >= 0 {
		// The Cues lie past the head, such as at the end of a file made for download rather than
		// for streaming.
		data, err := s.fetch(ctx, file, at, cuesBytes)
		if err == nil {
			index.ReadCues(data)
		}
	}

	return pick(index.Points, index.Header(head), offset, whole)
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
func pick(points []cues.Point, header []byte, offset time.Duration, whole cut) cut {
	found := whole

	for _, point := range points {
		if point.At > offset {
			break
		}

		found = cut{header: header, pos: point.Pos, start: point.At}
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
func (s *Source) fetch(ctx context.Context, file *resolvedAudio, first, limit int64) ([]byte, error) {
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
		return nil, fmt.Errorf("read audio: %w", httpx.RedactHost(err))
	}

	return data, nil
}
