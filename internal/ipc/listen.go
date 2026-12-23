// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/dirs"
)

// Socket is the running gofi's socket.
//
// The gofi commands connect to it. A command sent between [Bind] and [Socket.Serve] waits to be
// answered. Playback carries on without remote control when the socket cannot be bound, and the
// socket then serves nothing.
type Socket struct {
	// ln is the bound socket, or nil when it could not be bound.
	ln net.Listener
	// log receives the failures to bind and to serve.
	log *zerolog.Logger
}

// Socket limits.
const (
	// maxSocketPath is the longest socket path every OS accepts, the limit [dirs.Dirs.Socket] keeps
	// its path within.
	maxSocketPath = dirs.MaxSocketPath
	// socketMode keeps the socket private to the owner.
	socketMode = 0o600
)

var (
	// errPathTooLong is returned by [Listen] for a socket path the OS cannot bind.
	errPathTooLong = errors.New("socket path too long")
	// errNotSocket is returned by [Listen] when something other than a socket is at the path.
	errNotSocket = errors.New("not a socket")
)

// Listen binds the socket at path, replacing a socket left behind by an instance that exited
// without cleaning up.
//
// The caller must hold the instance lock, which makes any socket at path stale.
//
// Parameters:
//   - ctx: bounds the bind.
//   - path: the socket path. Its directory must exist and be private to the user.
//
// Returns:
//   - [net.Listener]: the listener, which removes the socket when closed.
//   - error: a refusal of a path too long to bind or of something other than a socket at path, or
//     the bind failure.
func Listen(ctx context.Context, path string) (net.Listener, error) {
	if len(path) > maxSocketPath {
		return nil, fmt.Errorf("%w: %s", errPathTooLong, path)
	}

	info, err := os.Lstat(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Nothing to replace.
	case err != nil:
		return nil, fmt.Errorf("check socket: %w", err)
	case info.Mode().Type() != fs.ModeSocket:
		return nil, fmt.Errorf("%w: %s", errNotSocket, path)
	default:
		err = os.Remove(path)
		if err != nil {
			return nil, fmt.Errorf("remove stale socket: %w", err)
		}
	}

	var config net.ListenConfig

	ln, err := config.Listen(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}

	err = os.Chmod(path, socketMode)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("protect socket: %w", err), ln.Close())
	}

	return ln, nil
}

// Bind binds the socket at path, logging one that cannot be bound.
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

// Close closes a socket that never served, since gofi failed to start. A command that waits on it
// gets [ErrNotRunning] from [Dial]. Closing a socket that served does nothing.
func (s *Socket) Close() {
	if s.ln == nil {
		return
	}

	_ = s.ln.Close()
}

// Serve answers the gofi commands on the socket through a server until the context is canceled, and
// logs why it stopped if it failed. A socket that could not be bound serves nothing.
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
