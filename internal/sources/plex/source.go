// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/splice"
)

// Connector hands out the server to talk to, and a fresh one when its token has expired.
type Connector interface {
	// Current returns the server with the token in use.
	Current(ctx context.Context) (*MediaServer, error)
	// Refresh renews the tokens and returns the server with the new one.
	Refresh(ctx context.Context) (*MediaServer, error)
}

// Source plays tracks from one server by their part key. Each stream is read ahead on its own
// goroutine, so the audio thread never waits on the network.
type Source struct {
	// conn hands out the server.
	conn Connector
}

// partFile is a track's file, read by byte ranges of its part.
type partFile struct {
	// server serves the part.
	server *MediaServer
	// key is the part key.
	key string
}

var (
	_ sources.Source = (*Source)(nil)
	_ sources.Seeker = (*Source)(nil)
	_ splice.Fetcher = partFile{server: nil, key: ""}
)

// NewSource returns a source that streams from the server conn hands out.
//
// Parameters:
//   - conn: hands out the server, refreshing its token when needed.
//
// Returns:
//   - *Source: the source.
func NewSource(conn Connector) *Source {
	return &Source{conn: conn}
}

// Open streams a track's file, renewing the token once if the server says it expired.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the part key, whose extension gives the codec.
//
// Returns:
//   - *media.Stream: the audio, read ahead.
//   - error: the stream failure.
func (s *Source) Open(ctx context.Context, ref string) (*media.Stream, error) {
	body, err := WithRefresh(ctx, s.conn, func(server *MediaServer) (io.ReadCloser, error) {
		return server.Stream(ctx, ref)
	})
	if err != nil {
		return nil, err
	}

	refetch := func(ctx context.Context, first int64) (*http.Response, error) {
		return WithRefresh(ctx, s.conn, func(server *MediaServer) (*http.Response, error) {
			return server.FileRange(ctx, ref, first, -1)
		})
	}

	codec := codecs.ForName(ref)

	return &media.Stream{
		Body:   readahead.Open(ctx, body, readahead.Resume{Refetch: refetch, Start: 0}, readahead.LimitFor(codec)),
		Redial: nil, Live: nil, Codec: codec, Path: "", Start: 0, Length: 0,
	}, nil
}

// OpenAt opens a track partway through by byte ranges of its file, renewing the token once if
// the server says it expired. MP3, FLAC and WAV files open at the byte where the offset lies.
// Other formats cannot, since a file part has no time offset.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the part key.
//   - offset: where to start.
//
// Returns:
//   - *media.Stream: the stream, read ahead, with where it starts.
//   - error: an error wrapping [decode.ErrNotSeekable] for a format or server that cannot, or
//     the request failure.
func (s *Source) OpenAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error) {
	stream, err := WithRefresh(ctx, s.conn, func(server *MediaServer) (*media.Stream, error) {
		return splice.Open(ctx, partFile{server: server, key: ref}, offset)
	})

	switch {
	case err == nil:
		return stream, nil
	case errors.Is(err, splice.ErrUnspliceable), errors.Is(err, httpx.ErrNoRanges):
		return nil, fmt.Errorf("%w: %w", decode.ErrNotSeekable, err)
	default:
		return nil, err
	}
}

// Fetch reads a byte range of the part's file.
//
// Parameters:
//   - ctx: bounds the read.
//   - first: the first byte.
//   - last: the last byte, or a negative number for the end of the file.
//
// Returns:
//   - *[http.Response]: the response.
//   - error: the request failure.
func (f partFile) Fetch(ctx context.Context, first, last int64) (*http.Response, error) {
	return f.server.FileRange(ctx, f.key, first, last)
}

// WithRefresh runs call on the current server, and once more on a refreshed one when the
// token turns out to have expired.
//
// Parameters:
//   - ctx: bounds getting and refreshing the server.
//   - conn: hands out the server.
//   - call: the call to make.
//
// Returns:
//   - T: the call's result.
//   - error: the call or refresh failure.
//
//nolint:ireturn // T is whatever call returns, not an interface chosen here.
func WithRefresh[T any](ctx context.Context, conn Connector, call func(server *MediaServer) (T, error)) (T, error) {
	var zero T

	server, err := conn.Current(ctx)
	if err != nil {
		return zero, err //nolint:wrapcheck // The connector names what failed.
	}

	result, err := call(server)
	if !errors.Is(err, ErrExpired) {
		return result, err
	}

	server, err = conn.Refresh(ctx)
	if err != nil {
		return zero, err //nolint:wrapcheck // The connector names what failed.
	}

	return call(server)
}
