// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Source plays songs from one server. Each stream is read ahead on its own goroutine, so the
// audio thread never waits on the network.
type Source struct {
	// client calls the server.
	client *Client
}

// ErrUnknownFormat is returned for a stream whose media type gofi cannot decode.
var ErrUnknownFormat = errors.New("unknown audio format")

// extensions maps the media types servers send to the file extension gofi decodes by.
var extensions = map[string]string{
	"audio/flac":      ".flac",
	"audio/x-flac":    ".flac",
	"audio/mpeg":      ".mp3",
	"audio/mp3":       ".mp3",
	"audio/ogg":       ".ogg",
	"audio/vorbis":    ".ogg",
	"application/ogg": ".ogg",
	"audio/wav":       ".wav",
	"audio/x-wav":     ".wav",
	"audio/wave":      ".wav",
}

var _ sources.Source = (*Source)(nil)

// NewSource returns a source that plays from client's server.
//
// Parameters:
//   - client: the server's client.
//
// Returns:
//   - *Source: the source.
func NewSource(client *Client) *Source {
	return &Source{client: client}
}

// Open streams a song.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the song ID.
//
// Returns:
//   - *sources.Stream: the stream, read ahead, named so its extension gives the codec.
//   - error: [ErrUnknownFormat], or the stream failure.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	stream, err := s.client.Stream(ctx, ref)
	if err != nil {
		return nil, err
	}

	mediaType, _, err := mime.ParseMediaType(stream.ContentType)
	if err != nil {
		mediaType = ""
	}

	ext, ok := extensions[strings.ToLower(mediaType)]
	if !ok {
		_ = stream.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, stream.ContentType)
	}

	return &sources.Stream{Body: httpx.NewReadAhead(stream.Body, 0), Name: ref + ext}, nil
}
