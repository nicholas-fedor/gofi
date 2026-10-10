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

	"github.com/nicholas-fedor/gofi/internal/dirs"
)

// Socket limits.
const (
	// maxSocketPath is the longest socket path every OS accepts, the limit [dirs.Dirs.Socket]
	// keeps its path within.
	maxSocketPath = dirs.MaxSocketPath
	// socketMode keeps the socket private to the owner.
	socketMode = 0o600
)

var (
	// ErrPathTooLong is returned by [Listen] for a socket path the OS cannot bind.
	ErrPathTooLong = errors.New("socket path too long")
	// ErrNotSocket is returned by [Listen] when something other than a socket is at the path.
	ErrNotSocket = errors.New("not a socket")
	// ErrForeignPeer is reported when another user is at the other end of the socket: a client
	// that connects to the server, or a server that a client reaches.
	ErrForeignPeer = errors.New("connection from another user")
)

// Listen binds the socket at path, replacing a socket left behind by an instance that exited
// without cleaning up. The caller must hold the instance lock, which makes any socket at path
// stale.
//
// Parameters:
//   - ctx: bounds the bind.
//   - path: the socket path. Its directory must exist and be private to the user.
//
// Returns:
//   - [net.Listener]: the listener, which removes the socket when closed.
//   - error: [ErrPathTooLong], [ErrNotSocket], or the bind failure.
func Listen(ctx context.Context, path string) (net.Listener, error) {
	if len(path) > maxSocketPath {
		return nil, fmt.Errorf("%w: %s", ErrPathTooLong, path)
	}

	info, err := os.Lstat(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Nothing to replace.
	case err != nil:
		return nil, fmt.Errorf("check socket: %w", err)
	case info.Mode().Type() != fs.ModeSocket:
		return nil, fmt.Errorf("%w: %s", ErrNotSocket, path)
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
