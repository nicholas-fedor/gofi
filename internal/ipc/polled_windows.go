// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"syscall"
	"time"
)

// polledConn is a connection whose waiting read starts again every second.
//
// The Windows driver for Unix sockets can lose the peer's hang-up when it comes as a read starts to
// wait. That read never ends, while a new read reports the hang-up at once. See
// https://github.com/dotnet/runtime/issues/139515.
type polledConn struct {
	// Conn is the connection.
	net.Conn

	// deadline is the read deadline the caller set, or zero for none.
	deadline time.Time
	// mu guards deadline and the read deadline of Conn.
	mu sync.Mutex
}

// pollInterval is how long a read of a polled connection waits before it starts again.
const pollInterval = time.Second

// polled returns a polled connection over conn.
//
// Parameters:
//   - conn: the connection. Its read deadline is set only through the result from here on.
//
// Returns:
//   - [net.Conn]: the polled connection.
func polled(conn net.Conn) net.Conn {
	return &polledConn{Conn: conn, deadline: time.Time{}, mu: sync.Mutex{}}
}

// unixOf returns the Unix socket of a connection, polled or not.
//
// Parameters:
//   - conn: the connection.
//
// Returns:
//   - *[net.UnixConn]: the Unix socket.
//   - bool: whether conn is one.
func unixOf(conn net.Conn) (*net.UnixConn, bool) {
	if p, ok := conn.(*polledConn); ok {
		conn = p.Conn
	}

	unix, ok := conn.(*net.UnixConn)

	return unix, ok
}

// Read reads into buf. It waits until data arrives, the peer hangs up, or the read deadline passes.
//
// Parameters:
//   - buf: the buffer.
//
// Returns:
//   - int: the bytes read.
//   - error: [io.EOF] once the peer hung up, [os.ErrDeadlineExceeded] once the deadline passed, or
//     the read failure.
func (c *polledConn) Read(buf []byte) (int, error) {
	for {
		_ = c.arm() //nolint:errcheck // Only a closed connection refuses a deadline, and the read reports that.

		// Starting a read again could lose the data that arrives meanwhile. The wait takes no data, and
		// the read after it has something to report at once.
		if c.restarts(c.wait()) {
			continue
		}

		n, err := c.Conn.Read(buf)
		if n > 0 || !c.restarts(err) {
			return n, err //nolint:wrapcheck // A reader returns io.EOF as it is.
		}
	}
}

// SetDeadline sets the deadline of the reads and writes, the waiting ones included.
//
// Parameters:
//   - deadline: the time the reads and writes fail at, or zero for none.
//
// Returns:
//   - error: the failure to set it, such as on a closed connection.
func (c *polledConn) SetDeadline(deadline time.Time) error {
	err := c.SetReadDeadline(deadline)
	if err != nil {
		return err
	}

	return c.SetWriteDeadline(deadline) //nolint:wrapcheck // The connection says what failed.
}

// SetReadDeadline sets the deadline of the reads, a waiting one included.
//
// Parameters:
//   - deadline: the time the reads fail at, or zero for none.
//
// Returns:
//   - error: the failure to set it, such as on a closed connection.
func (c *polledConn) SetReadDeadline(deadline time.Time) error {
	c.mu.Lock()

	c.deadline = deadline

	c.mu.Unlock()

	return c.arm()
}

// arm sets when the connection's read ends, which is the caller's deadline or a second from now,
// whichever comes first.
//
// Returns:
//   - error: the failure to set it, such as on a closed connection.
func (c *polledConn) arm() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	next := time.Now().Add(pollInterval)
	if !c.deadline.IsZero() && c.deadline.Before(next) {
		next = c.deadline
	}

	err := c.Conn.SetReadDeadline(next)
	if err != nil {
		return fmt.Errorf("set read deadline: %w", err)
	}

	return nil
}

// restarts reports whether a wait or a read that failed starts again. It does when its second is up
// and the caller's deadline has not passed.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - bool: whether to start again.
func (c *polledConn) restarts(err error) bool {
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		return false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	return c.deadline.IsZero() || time.Now().Before(c.deadline)
}

// wait waits until the connection has data or a hang-up to read, and leaves it for the read. It
// returns at once on a connection that is no socket.
//
// Go waits on Windows with a read of zero bytes, which ends at once when data is there already.
//
// Returns:
//   - error: the end of the read deadline or the connection's failure.
func (c *polledConn) wait() error {
	socket, ok := c.Conn.(syscall.Conn)
	if !ok {
		return nil
	}

	raw, err := socket.SyscallConn()
	if err != nil {
		return fmt.Errorf("wait for data: %w", err)
	}

	waited := false

	// Read calls the func, waits for data when it returns false, and calls it again.
	err = raw.Read(func(uintptr) bool {
		done := waited

		waited = true

		return done
	})
	if err != nil {
		return fmt.Errorf("wait for data: %w", err)
	}

	return nil
}
