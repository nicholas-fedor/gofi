// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ranged"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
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

// Endpoints are where a YouTube source reaches its services besides yt-dlp. Only the end-to-end
// tests change them, to reach their fakes. The zero Endpoints are YouTube's and Google's own.
type Endpoints struct {
	// YouTube is the address of a server with the paths of YouTube's internal API, or "" for YouTube.
	YouTube string
	// Google is the base URL of a server with Google's paths that the sign-in and the Data API send
	// their requests to, or "" for Google.
	Google string
	// LoopbackMedia lets the source fetch media over plain http from the loopback address, where
	// the end-to-end tests serve it, beside YouTube's own hosts.
	LoopbackMedia bool
}

// loopbackMedia is the address the end-to-end tests' fake media server listens on.
const loopbackMedia = "127.0.0.1"

var (
	// A format's file is fetched in ranges for the seek.
	_ seek.Fetcher = formatFetcher{media: nil, file: nil}
	// errNotDirect is returned for a format gofi does not fetch itself, which plays through
	// yt-dlp's download.
	errNotDirect = errors.New("the format plays through yt-dlp's download")
	// mediaHosts are the hosts, with their subdomains, that gofi fetches YouTube's media from
	// itself.
	mediaHosts = []string{"googlevideo.com", "youtube.com"}
)

// Open resolves a video's audio, or takes it from the cache while its URL is fresh, and starts its
// stream.
//
// A video marked unavailable fails at once, without yt-dlp.
//
// gofi fetches the audio itself in ranges, without cookies, when YouTube or yt-dlp gives a plain HTTPS
// media URL and the first range answers. A signed URL's first range answers both when yt-dlp holds
// cookies for its host and when it holds none.
//
// Otherwise, such as for a live stream or a URL YouTube refuses without cookies, yt-dlp downloads
// the audio to its output from what the resolve printed. It reads the browser's cookies when the
// source reads them, and the stream reads its output instead.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//
// Returns:
//   - *audio.Stream: the audio, read ahead, named by its format so ffmpeg decodes it.
//   - error: an error for a bad ref, [refusal.ErrUnavailable], or the resolve or start failure.
func (s *service) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	return s.play(ctx, ref, func(file *resolve.Audio) (*audio.Stream, error) {
		body, err := s.media.Open(ctx, ref, file, 0)
		if err != nil {
			return nil, err
		}

		// The read-ahead needs no stall guard of its own, because the ranged reader requests a
		// range again when it sends nothing.
		return &audio.Stream{
			Body: readahead.New(body, 0), Redial: nil, Live: nil, Codec: file.Codec(), Path: "", Start: 0,
			Length: file.Duration,
		}, nil
	})
}

// OpenAt starts a video's audio partway through.
//
// yt-dlp's format details have no index, so gofi reads the start of the file itself, through
// [seek.Find]. A WebM file's Cues, or a fragmented MP4 file's sidx, locate the Cluster or fragment
// a decoder can start at.
//
// The stream is the file's header followed by the file from there, with [audio.Stream.Start] at
// that point's time. The [source.Registry] decodes and drops the rest of the way to the offset.
//
// A file without an index reads from its start.
//
// The yt-dlp download also reads from the start. A stream falls back to it for a live stream, or
// when YouTube refuses its head or the cut. Both are decoded and dropped up to the offset.
//
// gofi fetches the head and the cut without cookies, even for a source that reads them.
//
// The format comes from the cache while its URL is fresh, so a seek soon after an open runs no
// yt-dlp. A video marked unavailable fails at once.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the audio, read ahead, starting at or before offset.
//   - error: an error for a bad ref, [refusal.ErrUnavailable], or the resolve or start failure.
func (s *service) OpenAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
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

		// The read-ahead needs no stall guard of its own, because the ranged reader requests a
		// range again when it sends nothing.
		return &audio.Stream{
			Body: readahead.New(stream, 0), Redial: nil, Live: nil, Codec: file.Codec(), Path: "", Start: start,
			Length: file.Duration,
		}, nil
	})
}

// openPipe streams a video's audio through yt-dlp's output. That is for media gofi does not fetch
// itself, which is a live stream or a URL YouTube refuses without cookies.
//
// yt-dlp downloads the audio from the info the resolve printed, which it reads on its input, and
// does not extract the video a second time. With a source that has browser cookies, yt-dlp, and
// never gofi, reads them and sends the ones it holds for the media's host.
//
// A download from the info that fails makes yt-dlp extract the video again from its watch page.
// Without the info, such as when yt-dlp printed too little to build it, the download extracts the
// video from its watch page.
//
// The download starts once YouTube serves the URL. One that then sends nothing for 20 seconds ends
// the read.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - file: the resolved format, whose ID the download keeps to.
//
// Returns:
//   - *audio.Stream: the audio, read ahead.
//   - error: an error for a bad ref, the cause of ctx, or the start failure.
func (s *service) openPipe(ctx context.Context, ref string, file *resolve.Audio) (*audio.Stream, error) {
	page, err := links.VideoPage(ref)
	if err != nil {
		return nil, err
	}

	args, err := s.args()
	if err != nil {
		return nil, err
	}

	run := args.Pipe(page, file.FormatID)
	if file.Info != nil {
		run = args.PipeInfo(file.FormatID)
	}

	err = file.WaitAvailable(ctx)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", ref, err)
	}

	body, err := s.runner.Pipe(ctx, run, file.Info)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", ref, err)
	}

	// yt-dlp's output cannot be asked for again from a byte, so a download that sends nothing ends
	// the read rather than resuming.
	return &audio.Stream{
		Body: readahead.New(readahead.NewStallGuard(body, s.idle), 0), Redial: nil, Live: nil, Codec: file.Codec(),
		Path: "", Start: 0, Length: file.Duration,
	}, nil
}

// play opens a video through direct with its cached or resolved format.
//
// A format gofi does not fetch itself goes to yt-dlp's download. When YouTube refuses the first
// request of a cached format, or of one it gave gofi itself, the format is dropped and resolved again
// once. A fresh format yt-dlp resolved that YouTube refuses goes to yt-dlp's download.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - direct: opens the stream gofi fetches itself from a format, or fails with the first request's
//     failure.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: an error for a bad ref, [refusal.ErrUnavailable] for a video marked unavailable, or the resolve or
//     start failure.
func (s *service) play(
	ctx context.Context, ref string, direct func(file *resolve.Audio) (*audio.Stream, error),
) (*audio.Stream, error) {
	if s.resolver.Unavailable(ref) {
		return nil, fmt.Errorf("open %s: %w", ref, refusal.ErrUnavailable)
	}

	file, again, err := s.resolver.Format(ctx, ref)
	if err != nil {
		return nil, err
	}

	stream, err := fetchDirect(file, direct)
	if again && errors.Is(err, ranged.ErrRefused) && ctx.Err() == nil {
		s.resolver.Drop(ref, file)

		file, _, err = s.resolver.Format(ctx, ref)
		if err != nil {
			return nil, err
		}

		stream, err = fetchDirect(file, direct)
	}

	if err == nil {
		return stream, nil
	}

	return s.takeOver(ctx, ref, file, err)
}

// takeOver plays a video that gofi could not fetch itself through yt-dlp's download.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - file: the resolved format.
//   - fetched: why gofi's own fetch failed.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: the cause of ctx, or the start failure. A fetch that failed on the network says why when
//     yt-dlp is not installed or failed itself.
func (s *service) takeOver(ctx context.Context, ref string, file *resolve.Audio, fetched error) (*audio.Stream, error) {
	if ctx.Err() != nil {
		return nil, fmt.Errorf("open %s: %w", ref, context.Cause(ctx))
	}

	stream, err := s.openPipe(ctx, ref, file)

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(fetched, errNotDirect), errors.Is(fetched, ranged.ErrRefused):
		// Only yt-dlp plays a format that gofi does not fetch or that YouTube refuses.
		return nil, err
	default:
		//nolint:wrapcheck // Both failures name the video.
		return nil, ytdlp.Reason(fmt.Errorf("open %s: %w", ref, fetched), err)
	}
}

// Fetch reads a byte range of the format's file.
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

// trusts reports whether gofi fetches media from an address itself. That is an https address on one
// of YouTube's media hosts, or, with [Endpoints.LoopbackMedia] set, the loopback address over plain
// http.
//
// Parameters:
//   - target: the media URL.
//
// Returns:
//   - bool: whether gofi fetches from it.
func (e Endpoints) trusts(target *url.URL) bool {
	if e.LoopbackMedia && target.Scheme == "http" && target.Hostname() == loopbackMedia {
		return true
	}

	return target.Scheme == "https" && httpx.InDomains(target.Hostname(), mediaHosts)
}

// fetchDirect opens the stream gofi fetches itself through direct.
//
// Parameters:
//   - file: the format.
//   - direct: opens the stream.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: a failure that says the format plays through yt-dlp's download, for a format gofi does
//     not fetch itself, or the first request's failure.
func fetchDirect(
	file *resolve.Audio, direct func(file *resolve.Audio) (*audio.Stream, error),
) (*audio.Stream, error) {
	if !file.Fetchable() {
		return nil, errNotDirect
	}

	return direct(file)
}
