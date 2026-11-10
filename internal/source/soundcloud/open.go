// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/stream/hls"
)

// Open starts a track's stream as AAC over HLS, which ffmpeg decodes. It plays at 160 kbit/s, or
// else at 96 kbit/s. The audio is read ahead from the CDN, without the account's token.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's URN.
//
// Returns:
//   - *audio.Stream: the audio.
//   - error: as [Source.OpenAt] returns.
func (s *Source) Open(ctx context.Context, ref string) (*audio.Stream, error) {
	return s.OpenAt(ctx, ref, 0)
}

// OpenAt starts a track's stream partway through, at the HLS segment that holds offset, with
// [audio.Stream.Start] saying where.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's URN.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the audio, read ahead.
//   - error: [ErrBadRef], [ErrPreviewOnly] for a track SoundCloud serves the account as a
//     preview alone, [ErrUnavailable] for one it does not stream, [ErrDRM], an HLS refusal such
//     as [hlsplaylist.ErrEncrypted], or as the API calls return.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
	err := checkTrack(ref)
	if err != nil {
		return nil, err
	}

	known, _ := s.known.get(ref)

	switch known.access {
	case catalog.PreviewOnly:
		return nil, ErrPreviewOnly
	case catalog.Unavailable:
		return nil, ErrUnavailable
	case catalog.Available:
	default:
	}

	links, err := s.streams(ctx, ref)
	if err != nil {
		return nil, err
	}

	return s.openStream(ctx, &links, offset)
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
//   - *audio.Stream: the audio, read ahead, named by its segments' format.
//   - error: [ErrDRM], the HLS reader's refusal, or the link's failure.
func (s *Source) openHLS(ctx context.Context, link string, offset time.Duration) (*audio.Stream, error) {
	target, err := s.api.media(ctx, link)
	if err != nil {
		return nil, fmt.Errorf("open the SoundCloud stream: %w", err)
	}

	opts := hls.Options{Title: nil, UserAgent: "", Start: offset, Fragmented: true}

	stream, err := hls.Open(ctx, s.media, target.String(), opts)
	if err != nil {
		return nil, streamFailure(fmt.Errorf("open the SoundCloud stream: %w", err))
	}

	// Each segment must arrive within its deadline of 30 seconds to 2 minutes, so a server that
	// stops sending ends the read without a stall guard.
	return &audio.Stream{
		Body: readahead.New(stream, 0), Redial: nil, Live: nil, Codec: stream.Encoding(), Path: "",
		Start: stream.Start(), Length: stream.Length(),
	}, nil
}

// openStream opens the transcoding the order prefers: AAC over HLS at 160 kbit/s, or else at 96
// kbit/s.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - links: the track's stream links.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the audio, read ahead.
//   - error: [ErrPreviewOnly] for a track with a preview alone, [ErrUnavailable] for one with no
//     stream, or the stream's failure.
func (s *Source) openStream(ctx context.Context, links *streamLinks, offset time.Duration) (*audio.Stream, error) {
	switch {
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
//   - error: [ErrUnavailable] for a track the API refuses or does not have, or the API call's
//     other failure: [ErrForeignLink], [ErrSignedOut] wrapped with [source.ErrSignIn],
//     [soundcloudkind.ErrRateLimited], an [*APIError], [ErrBadResponse], or the request failure
//     with its URL redacted.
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
