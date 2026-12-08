// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
	"github.com/nicholas-fedor/gofi/internal/stream/seek"
)

// itemFile is an item's original file, read by byte ranges of its static stream.
type itemFile struct {
	// client calls the server.
	client *api.Client
	// id is the item ID.
	id string
}

var (
	_ source.Seeker = (*player)(nil)
	_ seek.Fetcher  = itemFile{client: nil, id: ""}
)

// OpenAt opens an item partway through. MP3, FLAC and WAV files are read from the byte where
// the offset lies, as they are. WebM and fragmented MP4 files are read from the last cluster or
// fragment their index names at or before the offset. Other formats are transcoded to MP3 from
// the offset.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the item ID.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [audio.ErrNotSeekable] for a server that sends no byte ranges, or
//     the request failure. A stream whose media type gofi cannot decode fails with an error of its
//     own.
func (s *player) OpenAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
	transcode := func(ctx context.Context, offset time.Duration) (*audio.Stream, error) {
		return s.transcodeAt(ctx, ref, offset)
	}

	return seek.OpenAt(ctx, itemFile{client: s.client, id: ref}, offset, transcode)
}

// Fetch reads a byte range of the item's file.
//
// Parameters:
//   - ctx: bounds the read.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the request failure.
func (f itemFile) Fetch(ctx context.Context, first, last int64) (*http.Response, error) {
	return f.client.FileRange(ctx, f.id, first, last)
}

// transcodeAt opens an item that is not an MP3 transcoded from offset. When the connection drops
// or sends nothing for 20 seconds, the stream requests the rest of the transcode from the first
// byte it has not read. A server that cannot send it fails the read.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the item ID.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the stream, read ahead.
//   - error: an error for a stream whose media type gofi cannot decode, or the request failure.
func (s *player) transcodeAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
	resp, err := s.client.StreamAt(ctx, s.userID, ref, offset, 0)
	if err != nil {
		return nil, err
	}

	contentType := resp.Header.Get("Content-Type")

	codec := audio.CodecForMIME(contentType)
	if codec == audio.CodecUnknown {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %q", errUnknownFormat, contentType)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return s.client.StreamAt(ctx, s.userID, ref, offset, first)
	}
	body := readahead.Open(ctx, resp.Body, readahead.Resume{Refetch: refetch, Start: 0}, readahead.LimitFor(codec))

	return &audio.Stream{
		Body: body, Redial: nil, Live: nil, Codec: codec, Path: "",
		Start: offset.Truncate(api.TickDuration), Length: 0,
	}, nil
}
