// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"fmt"
	"net"

	"github.com/rs/zerolog"
)

// Socket is the running gofi's socket, which the gofi commands reach it on. It is bound from
// the start, so a command sent while gofi starts waits to be answered rather than finding no
// gofi. Playback carries on without remote control when the socket cannot be bound, and the
// socket then serves nothing.
type Socket struct {
	// ln is the bound socket, or nil when it could not be bound.
	ln net.Listener
	// log receives the failures to bind and to serve.
	log *zerolog.Logger
}

// Bind binds the socket at path, as [Listen] does, and logs a socket that cannot be bound.
//
// Parameters:
//   - ctx: bounds binding the socket.
//   - path: the socket path, such as [dirs.Dirs.Socket] names it.
//   - log: the logger for the failures to bind and to serve.
//
// Returns:
//   - *Socket: the socket, which serves nothing when it could not be bound.
func Bind(ctx context.Context, path string, log *zerolog.Logger) *Socket {
	ln, err := Listen(ctx, path)
	if err != nil {
		log.Warn().Err(err).Msg("remote control is off")

		ln = nil
	}

	return &Socket{ln: ln, log: log}
}

// Close closes a socket that stops before it serves.
//
// Returns:
//   - error: the close failure, or nil.
func (s *Socket) Close() error {
	if s.ln == nil {
		return nil
	}

	err := s.ln.Close()
	if err != nil {
		return fmt.Errorf("close the socket: %w", err)
	}

	return nil
}

// Serve answers the gofi commands on the socket through srv until ctx is canceled, and logs why
// it stopped if it failed. A socket that could not be bound serves nothing.
//
// Parameters:
//   - ctx: cancellation for the server.
//   - srv: the server.
func (s *Socket) Serve(ctx context.Context, srv *Server) {
	if s.ln == nil {
		return
	}

	err := srv.Serve(ctx, s.ln)
	if err != nil {
		s.log.Error().Err(err).Msg("remote control stopped")
	}
}
