// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Source plays songs from one server. Each stream is read ahead on its own goroutine, so the
// audio thread never waits on the network, and a song seeks by opening again partway through.
type Source struct {
	// client calls the server.
	client *Client
	// offsets records whether the server starts a transcode partway through.
	offsets offsetSupport
}

// ErrUnknownFormat is returned for a stream whose media type gofi cannot decode.
var ErrUnknownFormat = errors.New("unknown audio format")

var _ sources.Source = (*Source)(nil)

// NewSource returns a source that plays from client's server.
//
// Parameters:
//   - client: the server's client.
//
// Returns:
//   - *Source: the source.
func NewSource(client *Client) *Source {
	return &Source{client: client, offsets: offsetSupport{mu: sync.Mutex{}, known: false, ok: false}}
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

	codec := codecs.ForMIME(stream.ContentType)
	if codec == media.CodecUnknown {
		_ = stream.Body.Close()

		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, stream.ContentType)
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return s.client.FileRange(ctx, ref, first, -1)
	}
	resume := readahead.Resume{Refetch: refetch, Start: 0}
	body := readahead.Open(ctx, stream.Body, resume, readahead.LimitFor(codecs.Extension(codec)))

	return &sources.Stream{Body: body, Redial: nil, Name: ref + codecs.Extension(codec), Start: 0, Length: 0}, nil
}
