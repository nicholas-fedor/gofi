// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/innertube"
)

// Asking YouTube itself.
const (
	// askLimit bounds each step of asking YouTube for a video's audio, which takes well under a second.
	// yt-dlp resolves the video after them.
	askLimit = 10 * time.Second
	// learnLimit bounds the check of the audio a caller read with a video's details, so a slow media
	// server holds the caller back no longer.
	learnLimit = time.Second
	// tailBytes is how much of a file's end gofi reads to see that YouTube serves it.
	tailBytes = 1 << 10
)

// errPartial is returned when YouTube serves no file of a video to its end.
var errPartial = errors.New("YouTube serves no whole file")

// Learn keeps the audio of a video whose details the caller read, so an open of it soon after asks
// YouTube for nothing but the audio. It keeps nothing when YouTube does not serve the audio whole.
//
// Parameters:
//   - ctx: bounds the check, which takes a second at most.
//   - ref: the video ID.
//   - offered: the audio files YouTube gave with the details.
func (r *Resolver) Learn(ctx context.Context, ref string, offered []innertube.Audio) {
	ctx, cancel := context.WithTimeout(ctx, learnLimit)
	defer cancel()

	if r.isIndirect(ref) {
		return
	}

	file, err := r.whole(ctx, offered, "")
	if err == nil {
		r.keep(ref, file)
	}
}

// ask resolves a video's audio through YouTube itself, which gives an Opus file and an AAC file.
//
// Parameters:
//   - ctx: bounds the requests. Those for the video take ten seconds at most, and so do those for its files.
//   - ref: the video ID.
//   - id: the format ID to renew, or "" for either file.
//
// Returns:
//   - *Audio: the format.
//   - error: the requests' failure, or an error for a video without a whole file of the format.
func (r *Resolver) ask(ctx context.Context, ref, id string) (*Audio, error) {
	asking, stopAsking := context.WithTimeout(ctx, askLimit)
	defer stopAsking()

	offered, err := r.tube.Audio(asking, ref)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", ref, err)
	}

	// The files get time of their own. An app that never answers uses up all the time for the answers, and
	// the other app's file still plays.
	reading, stopReading := context.WithTimeout(ctx, askLimit)
	defer stopReading()

	file, err := r.whole(reading, offered, id)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", ref, err)
	}

	return file, nil
}

// offered returns the format of a file YouTube offers, at a host that DNS has an address for.
//
// Parameters:
//   - ctx: bounds the DNS lookups.
//   - from: the file.
//
// Returns:
//   - *Audio: the format, which YouTube serves at once.
func (r *Resolver) offered(ctx context.Context, from *innertube.Audio) *Audio {
	return &Audio{
		Available: time.Time{}, Header: http.Header{"User-Agent": {from.Agent}}, trusts: r.trusts,
		URL: r.reachable(ctx, from.URL), FormatID: from.ID, ext: from.Extension, protocol: "https", Info: nil,
		Size: from.Size, Chunk: maxChunk, Duration: from.Duration, asked: true,
	}
}

// servesEnd reports whether YouTube serves the last bytes of a file.
//
// Parameters:
//   - ctx: bounds the request.
//   - file: the file.
//
// Returns:
//   - bool: whether it answers with the end of a file of the same size.
func (r *Resolver) servesEnd(ctx context.Context, file *Audio) bool {
	first := max(file.Size-tailBytes, 0)

	req, err := file.Request(ctx, first, file.Size-1)
	if err != nil {
		return false
	}

	resp, err := r.media.Do(req)
	if err != nil {
		return false
	}

	defer func() { _ = resp.Body.Close() }()

	size, err := httpx.Partial(resp, first)
	if err != nil || size != file.Size {
		return false
	}

	// Reading the answer to its end keeps the connection for the first range that plays.
	_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, tailBytes+1))

	return err == nil
}

// whole returns the first file that YouTube serves whole.
//
// YouTube serves some files only in part and refuses the rest while they play. The last bytes of a file
// tell the two apart.
//
// Parameters:
//   - ctx: bounds the requests.
//   - offered: the files, the best first.
//   - id: the format ID, or "" for any file.
//
// Returns:
//   - *Audio: the format.
//   - error: an error when YouTube serves none of them whole.
func (r *Resolver) whole(ctx context.Context, offered []innertube.Audio, id string) (*Audio, error) {
	for i := range offered {
		if id != "" && id != offered[i].ID {
			continue
		}

		file := r.offered(ctx, &offered[i])
		if file.Fetchable() && r.servesEnd(ctx, file) {
			return file, nil
		}
	}

	return nil, errPartial
}
