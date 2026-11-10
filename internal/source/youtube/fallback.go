// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// openPipe streams a video's audio through yt-dlp's output, for media gofi does not fetch
// itself: a live stream, or a URL YouTube refuses without cookies. yt-dlp downloads the audio
// from the info the resolve printed, which it reads on its input. So it does not extract the
// video a second time. It reads the browser's cookies itself when the source has them. It sends
// the ones it holds for the media's host, which gofi never does. A download from the info
// that fails makes yt-dlp extract the video again from its watch page. Without the info, as
// when yt-dlp printed too little to build it, the download extracts the video from its watch
// page. A download that sends nothing for 20 seconds ends the read.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID.
//   - file: the resolved format, whose ID the download keeps to.
//
// Returns:
//   - *audio.Stream: the audio, read ahead.
//   - error: [links.ErrBadRef], or the start failure.
func (s *Source) openPipe(ctx context.Context, ref string, file *resolve.Audio) (*audio.Stream, error) {
	page, err := links.VideoPage(ref)
	if err != nil {
		return nil, err
	}

	selector := file.FormatID
	if selector == "" {
		selector = ytdlp.AudioFormat
	}

	args, err := s.args()
	if err != nil {
		return nil, err
	}

	run := args.Pipe(page, selector)
	if file.Info != nil {
		run = args.PipeInfo(selector)
	}

	body, err := s.runner.Pipe(ctx, run, file.Info)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", ref, err)
	}

	// yt-dlp's output cannot be asked for again from a byte, so a download that sends nothing
	// ends the read rather than resuming.
	return &audio.Stream{
		Body: readahead.New(readahead.NewStallGuard(body, s.idle), 0), Redial: nil, Live: nil, Codec: file.Codec(),
		Path: "", Start: 0, Length: file.Duration,
	}, nil
}
