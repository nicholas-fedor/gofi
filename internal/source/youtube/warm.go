// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// warmSlots is how many warms resolve at once: the row under the cursor and the first entry of
// a playlist that opens, so a burst of rows never runs a yt-dlp each.
const warmSlots = 2

var (
	// errNotDirect is returned for a format gofi does not fetch itself, which plays through
	// yt-dlp's download.
	errNotDirect = errors.New("the format plays through yt-dlp's download")
	// errAbandoned is returned while waiting on a resolve whose own caller stopped waiting, so
	// the caller still waiting resolves the video itself.
	errAbandoned = errors.New("the resolve waited on was abandoned")
)

// Warm resolves a video into the cache, so an open of it soon after runs no yt-dlp. A warm of a
// video that is fresh in the cache, or already resolving, waits for that one rather than
// running another. At most two warms resolve at once. A video YouTube reports unavailable is
// marked as [Source.Unavailable] says, and nothing else of a failed warm stays. It plays
// nothing.
//
// Parameters:
//   - ctx: bounds the warm, and the resolve it runs.
//   - ref: the video ID.
//
// Returns:
//   - error: [links.ErrBadRef], [ytdlp.ErrUnavailable] for a video marked unavailable, the cause of ctx, or
//     the resolve's failure.
func (s *Source) Warm(ctx context.Context, ref string) error {
	if s.cache.isGone(ref) {
		return fmt.Errorf("warm %s: %w", ref, ytdlp.ErrUnavailable)
	}

	if ctx.Err() != nil {
		return fmt.Errorf("warm %s: %w", ref, context.Cause(ctx))
	}

	if !s.cache.pending(ref) {
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-ctx.Done():
			return fmt.Errorf("warm %s: %w", ref, context.Cause(ctx))
		}
	}

	_, _, err := s.media(ctx, ref)

	return err
}

// Unavailable reports whether YouTube reported the video unavailable this session: removed,
// private or blocked where the user is, as a resolve found or as the Data API's listing left it
// out. It runs nothing.
//
// Parameters:
//   - ref: the video ID.
//
// Returns:
//   - bool: whether the video is marked.
func (s *Source) Unavailable(ref string) bool {
	return s.cache.isGone(ref)
}

// media returns a video's audio format from the cache while its URL is fresh, from the resolve
// of it in flight, or from a resolve of its own, which the cache then keeps. A resolve in flight
// that ends because its own caller stopped waiting is run again by a caller still waiting.
//
// Parameters:
//   - ctx: bounds the wait and the resolve.
//   - ref: the video ID.
//
// Returns:
//   - *media: the format, which no one changes.
//   - bool: whether it came from the cache, so YouTube may refuse its URL.
//   - error: [links.ErrBadRef], the cause of ctx, or the resolve's failure.
func (s *Source) media(ctx context.Context, ref string) (*resolvedAudio, bool, error) {
	for {
		kept, run, leads := s.cache.begin(ref)

		switch {
		case kept != nil:
			return kept, true, nil
		case leads:
			file, err := s.resolvePlay(ctx, ref, ytdlp.AudioFormat)

			s.cache.finish(ref, run, file, err, ctx.Err() != nil)

			if err != nil {
				return nil, false, err
			}

			return file, false, nil
		default:
			file, err := await(ctx, ref, run)
			if errors.Is(err, errAbandoned) {
				continue
			}

			if err != nil {
				return nil, false, err
			}

			return file, false, nil
		}
	}
}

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
	ctx context.Context, ref string, direct func(file *resolvedAudio) (*audio.Stream, error),
) (*audio.Stream, error) {
	if s.cache.isGone(ref) {
		return nil, fmt.Errorf("open %s: %w", ref, ytdlp.ErrUnavailable)
	}

	file, cached, err := s.media(ctx, ref)
	if err != nil {
		return nil, err
	}

	stream, err := fetchDirect(file, direct)
	if cached && errors.Is(err, ErrRefused) && ctx.Err() == nil {
		s.cache.drop(ref, file)

		file, _, err = s.media(ctx, ref)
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

// await waits for a resolve in flight.
//
// Parameters:
//   - ctx: bounds the wait.
//   - ref: the video ID.
//   - run: the resolve.
//
// Returns:
//   - *media: the format it resolved.
//   - error: a failure that says the resolve was abandoned, when its own caller stopped waiting
//     while this one still waits, so this caller resolves the video itself. Otherwise, the cause
//     of ctx or the resolve's failure.
func await(ctx context.Context, ref string, run *flight) (*resolvedAudio, error) {
	select {
	case <-run.done:
	case <-ctx.Done():
		return nil, fmt.Errorf("resolve %s: %w", ref, context.Cause(ctx))
	}

	switch {
	case run.abandoned && ctx.Err() == nil:
		return nil, errAbandoned
	case run.err != nil:
		return nil, run.err
	default:
		return run.file, nil
	}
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
	file *resolvedAudio, direct func(file *resolvedAudio) (*audio.Stream, error),
) (*audio.Stream, error) {
	if !file.fetchable() {
		return nil, errNotDirect
	}

	return direct(file)
}

// gone reports whether a resolve failed because YouTube reports the video unavailable.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether it matches [ytdlp.ErrUnavailable] and not [ytdlp.ErrSignIn].
func gone(err error) bool {
	return errors.Is(err, ytdlp.ErrUnavailable) && !errors.Is(err, ytdlp.ErrSignIn)
}
