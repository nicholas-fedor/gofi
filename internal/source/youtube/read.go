// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// askPlaylist returns what asks YouTube itself for a playlist.
//
// Parameters:
//   - playlist: the playlist, mix, or album ID.
//   - video: the video a mix starts from, or "" for the mix's own start.
//   - limit: the most videos.
//
// Returns:
//   - func(ctx [context.Context]) (entry, error): asks for the playlist.
func (s *service) askPlaylist(playlist, video string, limit int) func(ctx context.Context) (entry, error) {
	return func(ctx context.Context) (entry, error) {
		found, err := s.tube.Playlist(ctx, playlist, video, limit)
		listing := listingEntry(found.Videos, videoEntry)

		listing.ID, listing.Thumbnails = playlist, thumbnailsOf(found.Thumbnails)

		return listing, err //nolint:wrapcheck // The caller turns to yt-dlp and names the listing.
	}
}

// read reads a listing or a video from YouTube itself, or through yt-dlp when YouTube's answer does
// not serve, and remembers the thumbnails.
//
// A source that reads browser cookies uses yt-dlp alone, which answers as the signed-in user.
//
// Parameters:
//   - ctx: bounds the requests and the run.
//   - ask: asks YouTube itself.
//   - run: returns the arguments of the run of yt-dlp that reads the same.
//
// Returns:
//   - entry: the listing or the video.
//   - error: the cookies' failure, or as [ytdlp.Fallback] returns.
func (s *service) read(
	ctx context.Context, ask func(ctx context.Context) (entry, error), run func(args ytdlp.Args) []string,
) (entry, error) {
	through := func(ctx context.Context) (entry, error) { return s.runEntry(ctx, run) }

	var (
		found entry
		err   error
	)

	if s.login.Cookies != nil {
		found, err = through(ctx)
	} else {
		found, err = ytdlp.Fallback(ctx, ask, through)
	}

	if err != nil {
		return entry{}, err //nolint:wrapcheck // The failures of both ways say what failed.
	}

	s.keepThumbs(&found)

	return found, nil
}

// runEntry reads a listing or a video through yt-dlp, with the browser cookies when the source reads
// them.
//
// Parameters:
//   - ctx: bounds the run.
//   - run: returns the run's arguments.
//
// Returns:
//   - entry: the listing or the video.
//   - error: the cookies' failure, [ytdlp.ErrBadOutput], or the run's failure.
func (s *service) runEntry(ctx context.Context, run func(args ytdlp.Args) []string) (entry, error) {
	args, err := s.args()
	if err != nil {
		return entry{}, err
	}

	var found entry

	err = s.runner.Read(ctx, run(args), &found)
	if err != nil {
		return entry{}, err //nolint:wrapcheck // The run's error names yt-dlp, and the caller names the listing.
	}

	return found, nil
}

// keepThumbs remembers the thumbnails of a listing or a video, and of a listing's entries.
//
// Parameters:
//   - found: the listing or the video.
func (s *service) keepThumbs(found *entry) {
	s.thumbs.keep(found.ID, found.Thumbnails)

	for i := range found.Entries {
		s.thumbs.keep(found.Entries[i].ID, found.Entries[i].Thumbnails)
	}
}
