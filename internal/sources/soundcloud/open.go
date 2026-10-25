// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/stream/hls"
)

// Playing a track.
const (
	// progressiveRate is the bytes a second of the progressive MP3, at its 128 kbit/s.
	progressiveRate = 128_000 / 8
	// progressiveName names the progressive MP3's decoder.
	progressiveName = "track.mp3"
	// hlsName starts the name of an HLS stream, whose segments' format gives the extension.
	hlsName = "track"
)

// Open starts a track's stream: a progressive MP3 when SoundCloud gives one, then MP3 over HLS,
// then AAC over HLS, at 160 kbit/s or else 96 kbit/s, which ffmpeg decodes. The audio is read
// ahead, from the CDN, without the account's token.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's URN.
//
// Returns:
//   - *sources.Stream: the audio.
//   - error: as [Source.OpenAt] returns.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	return s.OpenAt(ctx, ref, 0)
}

// OpenAt starts a track's stream partway through: a progressive MP3 at the byte that offset
// falls on at 128 kbit/s, or an HLS stream at the segment that holds offset, with
// [sources.Stream.Start] saying where.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's URN.
//   - offset: where to start.
//
// Returns:
//   - *sources.Stream: the audio, read ahead.
//   - error: [ErrBadRef], [ErrPreviewOnly] for a track SoundCloud serves the account as a
//     preview alone, [ErrUnavailable] for one it does not stream, [ErrDRM], an HLS refusal such
//     as [hls.ErrEncrypted], or as the API calls return.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*sources.Stream, error) {
	err := checkTrack(ref)
	if err != nil {
		return nil, err
	}

	known, _ := s.known.get(ref)

	switch known.access {
	case media.PreviewOnly:
		return nil, ErrPreviewOnly
	case media.Unavailable:
		return nil, ErrUnavailable
	case media.Available:
	default:
	}

	links, err := s.streams(ctx, ref)
	if err != nil {
		return nil, err
	}

	return s.openStream(ctx, &links, offset, known.duration)
}

// openHLS opens an HLS transcoding from the segment that holds offset, its fragmented MP4 with
// its initialization section first.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - link: the transcoding's stream link.
//   - offset: where to start.
//
// Returns:
//   - *sources.Stream: the audio, read ahead, named by its segments' format.
//   - error: [ErrDRM], the HLS reader's refusal, or the link's failure.
func (s *Source) openHLS(ctx context.Context, link string, offset time.Duration) (*sources.Stream, error) {
	target, err := s.api.media(ctx, link)
	if err != nil {
		return nil, fmt.Errorf("open the SoundCloud stream: %w", err)
	}

	opts := hls.Options{Title: nil, UserAgent: "", Start: offset, Fragmented: true}

	stream, err := hls.Open(ctx, s.media, target.String(), opts)
	if err != nil {
		return nil, streamFailure(fmt.Errorf("open the SoundCloud stream: %w", err))
	}

	return &sources.Stream{
		Body: readahead.New(stream, 0), Redial: nil, Name: hlsName + stream.Extension(), Start: stream.Start(),
		Length: stream.Length(),
	}, nil
}

// openProgressive opens the progressive MP3 from the byte offset falls on.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - link: the transcoding's stream link.
//   - offset: where to start.
//   - length: the track's length, or 0 when unknown.
//
// Returns:
//   - *sources.Stream: the audio, read ahead.
//   - error: [hls.ErrRefused] for a status other than the one asked, [httpx.ErrNoRanges] for a
//     CDN that ignores the range, or the request's failure, with its URL redacted.
func (s *Source) openProgressive(
	ctx context.Context, link string, offset, length time.Duration,
) (*sources.Stream, error) {
	target, err := s.api.media(ctx, link)
	if err != nil {
		return nil, fmt.Errorf("open the SoundCloud stream: %w", err)
	}

	first := max(int64(offset.Seconds()*progressiveRate), 0)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("open the SoundCloud stream: %w", httpx.Redact(err))
	}

	if first > 0 {
		req.Header.Set("Range", httpx.RangeHeader(first, -1))
	}

	resp, err := s.media.Do(req)
	if err != nil {
		return nil, fmt.Errorf("open the SoundCloud stream: %w", httpx.Redact(err))
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("open the SoundCloud stream: %w: HTTP %d", hls.ErrRefused, resp.StatusCode)
	}

	if first > 0 {
		_, err = httpx.Partial(resp, first)
		if err != nil {
			_ = resp.Body.Close()

			return nil, fmt.Errorf("open the SoundCloud stream: %w", err)
		}
	}

	return &sources.Stream{
		Body: readahead.New(resp.Body, 0), Redial: nil, Name: progressiveName,
		Start: time.Duration(first) * time.Second / progressiveRate, Length: length,
	}, nil
}

// openStream opens the transcoding the order prefers: a progressive MP3, then MP3 over HLS,
// then AAC over HLS at 160 kbit/s or else 96 kbit/s.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - links: the track's stream links.
//   - offset: where to start.
//   - length: the track's length, or 0 when unknown.
//
// Returns:
//   - *sources.Stream: the audio, read ahead.
//   - error: [ErrPreviewOnly] for a track with a preview alone, [ErrUnavailable] for one with no
//     stream, or the stream's failure.
func (s *Source) openStream(
	ctx context.Context, links *streamLinks, offset, length time.Duration,
) (*sources.Stream, error) {
	switch {
	case links.Progressive != "":
		return s.openProgressive(ctx, links.Progressive, offset, length)
	case links.MP3 != "":
		return s.openHLS(ctx, links.MP3, offset)
	case links.AAC != "":
		return s.openHLS(ctx, links.AAC, offset)
	case links.AAC96 != "":
		return s.openHLS(ctx, links.AAC96, offset)
	case links.Preview != "":
		return nil, ErrPreviewOnly
	default:
		return nil, ErrUnavailable
	}
}

// streams reads a track's stream links.
//
// Parameters:
//   - ctx: bounds the call.
//   - ref: the track's URN.
//
// Returns:
//   - streamLinks: the links of its transcodings.
//   - error: [ErrUnavailable] for a track the API refuses or does not have, or as [api.get]
//     returns.
func (s *Source) streams(ctx context.Context, ref string) (streamLinks, error) {
	var links streamLinks

	err := s.api.get(ctx, s.api.path(nil, "tracks", ref, "streams"), &links)

	switch {
	case refused(err):
		return streamLinks{}, fmt.Errorf("open %s: %w: %w", ref, ErrUnavailable, err)
	case err != nil:
		return streamLinks{}, fmt.Errorf("open %s: %w", ref, err)
	default:
		return links, nil
	}
}
