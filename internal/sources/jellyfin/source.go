// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Source plays one user's songs from one server. Each stream is read ahead on its own
// goroutine, so the audio thread never waits on the network.
type Source struct {
	// client calls the server.
	client *Client
	// userID is the user whose songs play.
	userID string
}

// ErrUnknownFormat is returned for a stream whose media type gofi cannot decode.
var ErrUnknownFormat = errors.New("unknown audio format")

var _ sources.Source = (*Source)(nil)

// NewSource returns a source that plays userID's songs from client's server.
//
// Parameters:
//   - client: the server's client, with a token.
//   - userID: the user.
//
// Returns:
//   - *Source: the source.
func NewSource(client *Client, userID string) *Source {
	return &Source{client: client, userID: userID}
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
	stream, err := s.client.Stream(ctx, s.userID, ref)
	if err != nil {
		return nil, err
	}

	ext, ok := httpx.AudioExtension(stream.ContentType)
	if !ok {
		_ = stream.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, stream.ContentType)
	}

	return &sources.Stream{
		Body: httpx.NewReadAhead(stream.Body, 0), Redial: nil, Name: ref + ext, Start: 0, Length: 0,
	}, nil
}
