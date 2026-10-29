// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// Source plays one user's songs from one server. Each stream is read ahead on its own
// goroutine, so the audio thread never waits on the network.
type Source struct {
	// client calls the server.
	client *Client
	// userID is the user whose songs play.
	userID string
	// containers are the formats the server sends as they are. It transcodes the rest to MP3.
	containers string
}

// ErrUnknownFormat is returned for a stream whose media type gofi cannot decode.
var ErrUnknownFormat = errors.New("unknown audio format")

var _ source.Source = (*Source)(nil)

// NewSource returns a source that plays userID's songs from client's server. The server sends
// the formats gofi decodes itself as they are, as it does for a server source built without
// ffmpeg.
//
// Parameters:
//   - client: the server's client, with a token.
//   - userID: the user.
//
// Returns:
//   - *Source: the source.
func NewSource(client *Client, userID string) *Source {
	return &Source{client: client, userID: userID, containers: streamContainers}
}

// Open streams a song.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the item ID.
//
// Returns:
//   - *media.Stream: the stream, read ahead, named so its extension gives the codec.
//   - error: [ErrUnknownFormat], or the stream failure.
func (s *Source) Open(ctx context.Context, ref string) (*media.Stream, error) {
	containers := s.containers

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
	body := readahead.Open(ctx, stream.Body, resume, readahead.LimitFor(codec))

	return &media.Stream{Body: body, Redial: nil, Live: nil, Codec: codec, Path: "", Start: 0, Length: 0}, nil
}
