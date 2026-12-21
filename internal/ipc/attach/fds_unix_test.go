// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package attach

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCanAttach covers Unix systems, which pass a terminal over the socket.
func TestCanAttach(t *testing.T) {
	t.Parallel()

	assert.True(t, CanAttach())
}

// TestReceiveTerminalTooMany covers an attach that passes more descriptors than a terminal has,
// which the server refuses after closing the ones the kernel already opened for it.
func TestReceiveTerminalTooMany(t *testing.T) {
	t.Parallel()

	_, err := os.Stat("/proc/self/fd")
	if err != nil {
		t.Skip("no /proc/self/fd to count descriptors in")
	}

	read, write, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = read.Close(); _ = write.Close() })

	dialed, accepted := unixPair(t)

	rights := syscall.UnixRights(int(read.Fd()), int(write.Fd()), int(read.Fd()))
	_, _, err = dialed.WriteMsgUnix([]byte{0}, rights, nil)
	require.NoError(t, err)

	_, _, err = receiveTerminal(accepted)
	require.ErrorIs(t, err, errNoTerminal)
	assert.Equal(t, 2, openCopies(t, read), "the received descriptors leak")
}

// unixPair returns the two ends of a connected Unix socket, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *net.UnixConn: the dialing end.
//   - *net.UnixConn: the accepting end.
func unixPair(t *testing.T) (*net.UnixConn, *net.UnixConn) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")

	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	dialed, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = dialed.Close() })

	accepted, err := ln.AcceptUnix()
	require.NoError(t, err)
	t.Cleanup(func() { _ = accepted.Close() })

	return dialed, accepted
}

// openCopies returns how many descriptors of this process refer to the same pipe as file.
//
// Parameters:
//   - t: the test.
//   - file: one end of the pipe.
//
// Returns:
//   - int: the descriptors open on the pipe, counting both ends.
func openCopies(t *testing.T, file *os.File) int {
	t.Helper()

	want, err := os.Readlink(filepath.Join("/proc/self/fd", strconv.Itoa(int(file.Fd()))))
	require.NoError(t, err)

	entries, err := os.ReadDir("/proc/self/fd")
	require.NoError(t, err)

	count := 0

	for _, entry := range entries {
		target, linkErr := os.Readlink(filepath.Join("/proc/self/fd", entry.Name()))
		if linkErr == nil && target == want {
			count++
		}
	}

	return count
}
