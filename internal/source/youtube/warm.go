// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ranged"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// errNotDirect is returned for a format gofi does not fetch itself, which plays through yt-dlp's
// download.
var errNotDirect = errors.New("the format plays through yt-dlp's download")

// play opens a video through direct with its cached or resolved format. A format gofi does not
// fetch itself goes to yt-dlp's download. When YouTube refuses the first request of a cached
// format, the format is dropped and resolved again once. A fresh format it refuses goes to
// yt-dlp's download.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - direct: opens the stream gofi fetches itself from a format, or fails with the first
//     request's failure.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: [links.ErrBadRef], [ytdlp.ErrUnavailable] for a video marked unavailable, or the resolve or
//     start failure.
func (s *Source) play(
	ctx context.Context, ref string, direct func(file *resolve.Audio) (*audio.Stream, error),
) (*audio.Stream, error) {
	if s.resolver.Unavailable(ref) {
		return nil, fmt.Errorf("open %s: %w", ref, ytdlp.ErrUnavailable)
	}

	file, cached, err := s.resolver.Format(ctx, ref)
	if err != nil {
		return nil, err
	}

	stream, err := fetchDirect(file, direct)
	if cached && errors.Is(err, ranged.ErrRefused) && ctx.Err() == nil {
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

	if ctx.Err() != nil {
		return nil, fmt.Errorf("open %s: %w", ref, context.Cause(ctx))
	}

	return s.openPipe(ctx, ref, file)
}

// fetchDirect opens the stream gofi fetches itself through direct.
//
// Parameters:
//   - file: the format.
//   - direct: opens the stream.
//
// Returns:
//   - *audio.Stream: the stream.
//   - error: a failure that says the format plays through yt-dlp's download, for a format gofi
//     does not fetch itself, or the first request's failure.
func fetchDirect(
	file *resolve.Audio, direct func(file *resolve.Audio) (*audio.Stream, error),
) (*audio.Stream, error) {
	if !file.Fetchable() {
		return nil, errNotDirect
	}

	return direct(file)
}
