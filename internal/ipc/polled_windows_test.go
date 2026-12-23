// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deafConn is a connection whose first read misses the peer's hang-up, as one on Windows can.
type deafConn struct {
	// Conn is an open connection on which nothing arrives. The first read waits on it.
	net.Conn

	// missed reports whether the first read has started.
	missed bool
}

// Read waits on the open connection the first time and reports the hang-up after that.
//
// Parameters:
//   - b: the buffer.
//
// Returns:
//   - int: the bytes read, which is always 0.
//   - error: the end of the first read's wait, or [io.EOF].
func (c *deafConn) Read(b []byte) (int, error) {
	if c.missed {
		return 0, io.EOF
	}

	c.missed = true

	return c.Conn.Read(b)
}

// newPolledPipe returns a polled connection and its peer.
//
// Parameters:
//   - t: the test, whose end closes both.
//
// Returns:
//   - *polledConn: the connection.
//   - [net.Conn]: the peer.
func newPolledPipe(t *testing.T) (*polledConn, net.Conn) {
	t.Helper()

	conn, peer := net.Pipe()

	t.Cleanup(func() {
		_ = conn.Close()
		_ = peer.Close()
	})

	return &polledConn{Conn: conn}, peer
}

// newSocketPair returns the two ends of a connection over a Unix socket.
//
// Parameters:
//   - t: the test, whose end closes both.
//
// Returns:
//   - client: the end that connected.
//   - server: the end that accepted.
func newSocketPair(t *testing.T) (client, server net.Conn) {
	t.Helper()

	path := socketPath(t)

	ln, err := Listen(t.Context(), path)
	require.NoError(t, err)

	defer func() { _ = ln.Close() }()

	var dialer net.Dialer

	client, err = dialer.DialContext(t.Context(), "unix", path)
	require.NoError(t, err)

	server, err = ln.Accept()
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})

	return client, server
}

// TestPolledConnMissedHangup covers a read that ends within a second of a hang-up it missed.
func TestPolledConnMissedHangup(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		pipe, _ := newPolledPipe(t)
		conn := &polledConn{Conn: &deafConn{Conn: pipe.Conn}}
		start := time.Now()

		_, err := conn.Read(make([]byte, 1))
		require.ErrorIs(t, err, io.EOF)
		assert.Equal(t, time.Second, time.Since(start))
	})
}

// TestPolledConnWaits covers a read that waits for data past several polls without a deadline.
func TestPolledConnWaits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		conn, peer := newPolledPipe(t)

		go func() {
			time.Sleep(3500 * time.Millisecond)

			_, _ = peer.Write([]byte("late"))
		}()

		got := make([]byte, 8)

		n, err := conn.Read(got)
		require.NoError(t, err)
		assert.Equal(t, "late", string(got[:n]))
	})
}

// TestPolledConnDeadline covers the deadlines that end a read. A deadline ends it on time, and so
// does one set or moved while the read waits.
func TestPolledConnDeadline(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// set sets the deadlines, from the start of the read.
		set func(conn net.Conn, start time.Time)
		// name names the case.
		name string
		// want is how long the read waits.
		want time.Duration
	}{
		{name: "between two polls", want: 2500 * time.Millisecond, set: func(conn net.Conn, start time.Time) {
			_ = conn.SetReadDeadline(start.Add(2500 * time.Millisecond))
		}},
		{name: "for reads and writes", want: 300 * time.Millisecond, set: func(conn net.Conn, start time.Time) {
			_ = conn.SetDeadline(start.Add(300 * time.Millisecond))
		}},
		{name: "already past", want: 0, set: func(conn net.Conn, start time.Time) {
			_ = conn.SetReadDeadline(start.Add(-time.Second))
		}},
		{name: "set while the read waits", want: 1200 * time.Millisecond, set: func(conn net.Conn, _ time.Time) {
			time.AfterFunc(1200*time.Millisecond, func() { _ = conn.SetReadDeadline(time.Now()) })
		}},
		{name: "moved while the read waits", want: 4 * time.Second, set: func(conn net.Conn, start time.Time) {
			_ = conn.SetReadDeadline(start.Add(1500 * time.Millisecond))

			time.AfterFunc(time.Second+time.Millisecond, func() { _ = conn.SetReadDeadline(start.Add(4 * time.Second)) })
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				conn, _ := newPolledPipe(t)
				start := time.Now()
				tt.set(conn, start)

				_, err := conn.Read(make([]byte, 1))
				require.ErrorIs(t, err, os.ErrDeadlineExceeded)
				assert.Equal(t, tt.want, time.Since(start))
			})
		})
	}
}

// TestPolledConnWriteDeadline covers a deadline for reads and writes that ends a write too.
func TestPolledConnWriteDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		conn, _ := newPolledPipe(t)
		require.NoError(t, conn.SetDeadline(time.Now().Add(time.Second)))

		_, err := conn.Write([]byte("nobody reads this"))
		require.ErrorIs(t, err, os.ErrDeadlineExceeded)
	})
}

// TestPolledConnClosed covers a read and the deadlines of a connection that was closed.
func TestPolledConnClosed(t *testing.T) {
	t.Parallel()

	conn, _ := newPolledPipe(t)
	require.NoError(t, conn.Close())

	_, err := conn.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.ErrClosedPipe)
	require.ErrorIs(t, conn.SetReadDeadline(time.Time{}), io.ErrClosedPipe)
	require.ErrorIs(t, conn.SetDeadline(time.Time{}), io.ErrClosedPipe)
}

// TestPolledConnReader covers the reads of a polled connection against the rules of [io.Reader].
func TestPolledConnReader(t *testing.T) {
	t.Parallel()

	conn, peer := newPolledPipe(t)
	content := strings.Repeat("a line of a message\n", 100)

	go func() {
		_, _ = io.WriteString(peer, content)
		_ = peer.Close()
	}()

	require.NoError(t, iotest.TestReader(conn, []byte(content)))
}

// TestPolledConnSocket covers reads over a socket, which wait for the data before they read it. Lines
// sent apart arrive whole, a deadline ends a read, and a hang-up or a close ends the reads.
func TestPolledConnSocket(t *testing.T) {
	t.Parallel()

	client, server := newSocketPair(t)
	conn := &polledConn{Conn: client}

	go func() {
		for _, line := range []string{"one\n", "two\n", "three\n"} {
			_, _ = io.WriteString(server, line)

			time.Sleep(5 * time.Millisecond)
		}
	}()

	got := make([]byte, len("one\ntwo\nthree\n"))

	_, err := io.ReadFull(conn, got)
	require.NoError(t, err)
	assert.Equal(t, "one\ntwo\nthree\n", string(got))

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(20*time.Millisecond)))

	_, err = conn.Read(got)
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)

	require.NoError(t, conn.SetReadDeadline(time.Time{}))
	require.NoError(t, server.Close())

	_, err = conn.Read(got)
	require.ErrorIs(t, err, io.EOF)

	require.NoError(t, conn.Close())

	_, err = conn.Read(got)
	require.ErrorIs(t, err, net.ErrClosed)
}

// TestPolled covers finding the Unix socket under a polled connection.
func TestPolled(t *testing.T) {
	t.Parallel()

	socket, _ := newSocketPair(t)

	for _, conn := range []net.Conn{socket, polled(socket)} {
		unix, ok := unixOf(conn)
		assert.True(t, ok)
		assert.Same(t, socket, unix)
	}

	pipe, _ := newPolledPipe(t)

	for _, conn := range []net.Conn{pipe, pipe.Conn} {
		_, ok := unixOf(conn)
		assert.False(t, ok, "a pipe is no Unix socket")
	}
}
