// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
	"github.com/nicholas-fedor/gofi/internal/stream/seek"
)

// songFile is a song's original file, read by byte ranges of its raw stream.
type songFile struct {
	// client calls the server.
	client *api.Client
	// id is the song ID.
	id string
}

// offsetSupport records whether the server starts a transcode partway through, once asked.
type offsetSupport struct {
	// mu guards known and ok.
	mu sync.Mutex
	// known reports whether the server was asked.
	known bool
	// ok reports whether the server starts a transcode partway through.
	ok bool
}

// transcodeOffset names the OpenSubsonic extension of a stream call that starts a transcode at
// its timeOffset.
const transcodeOffset = "transcodeOffset"

var (
	_ source.Seeker = (*Source)(nil)
	_ seek.Fetcher  = songFile{client: nil, id: ""}
)

// OpenAt opens a song partway through. MP3, FLAC and WAV files are read from the byte where the
// offset lies, as they are. Other formats are transcoded to MP3 from the offset by a server that
// starts transcodes partway through, which Navidrome does.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the song ID.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [audio.ErrNotSeekable] for a song the server cannot start
//     partway through, or the request failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
	stream, err := seek.Open(ctx, songFile{client: s.client, id: ref}, offset)

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(err, seek.ErrUnspliceable):
		return s.transcodeAt(ctx, ref, offset)
	case errors.Is(err, httpx.ErrNoRanges):
		return nil, fmt.Errorf("%w: %w", audio.ErrNotSeekable, err)
	default:
		return nil, fmt.Errorf("open at %s: %w", offset, err)
	}
}

// Fetch reads a byte range of the song's file.
//
// Parameters:
//   - ctx: bounds the read.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the request failure.
func (f songFile) Fetch(ctx context.Context, first, last int64) (*http.Response, error) {
	return f.client.FileRange(ctx, f.id, first, last)
}

// startsTranscodes reports whether the server starts a transcode partway through, asking it
// once.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - bool: whether it does.
//   - error: the call failure, other than a server that has no extensions to list.
func (s *Source) startsTranscodes(ctx context.Context) (bool, error) {
	s.offsets.mu.Lock()

	known, ok := s.offsets.known, s.offsets.ok
	s.offsets.mu.Unlock()

	if known {
		return ok, nil
	}

	names, err := s.client.Extensions(ctx)

	var apiErr *api.APIError

	switch {
	case errors.As(err, &apiErr):
		// A server that is not OpenSubsonic has no such extension.
	case err != nil:
		return false, err
	default:
		ok = slices.Contains(names, transcodeOffset)
	}

	s.offsets.mu.Lock()

	s.offsets.known, s.offsets.ok = true, ok
	s.offsets.mu.Unlock()

	return ok, nil
}

// transcodeAt opens a song that is not an MP3 transcoded from the whole second at or before
// offset. The caller drops what lies before the offset. A connection that drops or sends
// nothing for 20 seconds asks for the rest of the transcode from the byte it reached. A server
// that cannot send it fails the read.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the song ID.
//   - offset: where to start.
//
// Returns:
//   - *audio.Stream: the stream, read ahead.
//   - error: an error wrapping [audio.ErrNotSeekable] for a server that cannot,
//     [ErrUnknownFormat], or the request failure.
func (s *Source) transcodeAt(ctx context.Context, ref string, offset time.Duration) (*audio.Stream, error) {
	ok, err := s.startsTranscodes(ctx)
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, fmt.Errorf("%w: the server cannot start this song partway through", audio.ErrNotSeekable)
	}

	seconds := int64(offset / time.Second)

	resp, err := s.client.StreamAt(ctx, ref, seconds, 0)
	if err != nil {
		return nil, err
	}

	contentType := resp.Header.Get("Content-Type")

	codec := audio.CodecForMIME(contentType)
	if codec == audio.CodecUnknown {
		_ = resp.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, contentType)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return s.client.StreamAt(ctx, ref, seconds, first)
	}
	body := readahead.Open(ctx, resp.Body, readahead.Resume{Refetch: refetch, Start: 0}, readahead.LimitFor(codec))

	return &audio.Stream{
		Body: body, Redial: nil, Live: nil, Codec: codec, Path: "",
		Start: time.Duration(seconds) * time.Second, Length: 0,
	}, nil
}
