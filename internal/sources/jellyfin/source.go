// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Source plays one user's songs from one server. Each stream is read ahead on its own
// goroutine, so the audio thread never waits on the network.
type Source struct {
	// client calls the server.
	client *Client
	// userID is the user whose songs play.
	userID string
	// ffmpeg reports whether ffmpeg is installed, so the formats it decodes come as they are.
	ffmpeg atomic.Bool
}

// ErrUnknownFormat is returned for a stream whose media type gofi cannot decode.
var ErrUnknownFormat = errors.New("unknown audio format")

var (
	_ sources.Source     = (*Source)(nil)
	_ sources.FFmpegUser = (*Source)(nil)
)

// NewSource returns a source that plays userID's songs from client's server.
//
// Parameters:
//   - client: the server's client, with a token.
//   - userID: the user.
//
// Returns:
//   - *Source: the source.
func NewSource(client *Client, userID string) *Source {
	return &Source{client: client, userID: userID, ffmpeg: atomic.Bool{}}
}

// Open streams a song.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the item ID.
//
// Returns:
//   - *sources.Stream: the stream, read ahead, named so its extension gives the codec.
//   - error: [ErrUnknownFormat], or the stream failure.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	containers := s.containers()

	stream, err := s.client.Stream(ctx, s.userID, ref, containers)
	if err != nil {
		return nil, err
	}

	codec := codecs.ForMIME(stream.ContentType)
	if codec == media.CodecUnknown {
		_ = stream.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, stream.ContentType)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return s.client.StreamFrom(ctx, s.userID, ref, containers, first)
	}
	resume := readahead.Resume{Refetch: refetch, Start: 0}
	body := readahead.Open(ctx, stream.Body, resume, readahead.LimitFor(codecs.Extension(codec)))

	return &sources.Stream{Body: body, Redial: nil, Name: ref + codecs.Extension(codec), Start: 0, Length: 0}, nil
}

// UseFFmpeg says whether ffmpeg is installed. While it is, the server sends the formats ffmpeg
// decodes as they are, such as ALAC and WavPack, rather than transcoding them to MP3.
//
// Parameters:
//   - found: whether ffmpeg is installed.
func (s *Source) UseFFmpeg(found bool) {
	s.ffmpeg.Store(found)
}

// containers returns the formats the server is to send as they are.
//
// Returns:
//   - string: the formats gofi decodes itself, and those ffmpeg decodes while it is installed.
func (s *Source) containers() string {
	if s.ffmpeg.Load() {
		return ffmpegContainers
	}

	return streamContainers
}
