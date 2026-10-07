// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"
	"io"
	"path"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Connector hands out the server to talk to, and a fresh one when its token has expired.
type Connector interface {
	// Current returns the server with the token in use.
	Current(ctx context.Context) (*Server, error)
	// Refresh renews the tokens and returns the server with the new one.
	Refresh(ctx context.Context) (*Server, error)
}

// Source plays tracks from one server by their part key. Each stream is read ahead on its own
// goroutine, so the audio thread never waits on the network.
type Source struct {
	// conn hands out the server.
	conn Connector
}

var _ sources.Source = (*Source)(nil)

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
//   - *sources.Stream: the audio, read ahead.
//   - error: the stream failure.
func (s *Source) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	body, err := WithRefresh(ctx, s.conn, func(server *Server) (io.ReadCloser, error) {
		return server.Stream(ctx, ref)
	})
	if err != nil {
		return nil, err
	}

	return &sources.Stream{Body: httpx.NewReadAhead(body, 0), Name: "track" + path.Ext(ref)}, nil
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
func WithRefresh[T any](ctx context.Context, conn Connector, call func(server *Server) (T, error)) (T, error) {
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
