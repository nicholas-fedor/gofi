// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ranged"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
	"github.com/nicholas-fedor/gofi/internal/stream/seek"
)

// spliced is a header followed by the rest of a stream, closed through the rest.
type spliced struct {
	io.Reader
	io.Closer
}

// formatFetcher reads byte ranges of a resolved format's file, for [seek.Find].
type formatFetcher struct {
	// media requests the ranges.
	media *ranged.Client
	// file is the format.
	file *resolve.Audio
}

var _ seek.Fetcher = formatFetcher{media: nil, file: nil}

// OpenAt starts a video's audio partway through. yt-dlp's format details carry no index, so
// gofi reads the start of the file itself, through [seek.Find]. A WebM file's Cues, or a
// fragmented MP4 file's sidx, name the Cluster or fragment a decoder can start at. The stream is
// the file's header followed by the file from there, with [audio.Stream.Start] at that point's
// time. The [source.Registry] decodes and drops the rest of the way to offset. A file without an
// index reads from its start. So does the yt-dlp download a stream falls back to for a live
// stream, or when YouTube refuses its head or the cut. Both are decoded and dropped up to offset.
// gofi fetches the head and the cut without cookies, whether or not the source reads them. The
// format comes from the cache while its URL is fresh, so a seek soon after an open runs no
// yt-dlp. A video marked unavailable fails at once.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the audio, read ahead, starting at or before offset.
//   - error: [links.ErrBadRef], [ytdlp.ErrUnavailable], or the resolve or start failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
	return s.play(ctx, ref, func(file *resolve.Audio) (*audio.Stream, error) {
		cut, err := seek.Find(ctx, formatFetcher{media: s.media, file: file}, offset)

		var (
			first int64
			start time.Duration
		)

		switch {
		case err == nil:
			first, start = cut.First, cut.Start
		case errors.Is(err, seek.ErrUnspliceable), errors.Is(err, httpx.ErrNoRanges):
			// A file without an index, or one sent whole, reads from its start.
			cut = nil
		default:
			return nil, err //nolint:wrapcheck // The seek's failure says what failed.
		}

		body, err := s.media.Open(ctx, ref, file, first)
		if err != nil {
			return nil, err
		}

		stream := io.ReadCloser(body)

		if cut != nil {
			shaped, spliceErr := cut.Splice(body)
			if spliceErr != nil {
				_ = body.Close()

				return nil, spliceErr //nolint:wrapcheck // The splice's own failure says what failed.
			}

			stream = spliced{Reader: shaped, Closer: body}
		}

		// The ranged reader asks again for a range that sends nothing, so the read-ahead needs no
		// stall guard of its own.
		return &audio.Stream{
			Body: readahead.New(stream, 0), Redial: nil, Live: nil, Codec: file.Codec(), Path: "", Start: start,
			Length: file.Duration,
		}, nil
	})
}

// Fetch reads a byte range of the format's file, as [seek.Fetcher] does.
//
// Parameters:
//   - ctx: bounds the request.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response, with a 2xx status.
//   - error: the request failure, such as a [ranged.StatusError] YouTube refused it with.
func (f formatFetcher) Fetch(ctx context.Context, first, last int64) (*http.Response, error) {
	return f.media.Get(ctx, f.file, first, last)
}
