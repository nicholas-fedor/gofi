// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/sys/windows"
)

// TestHungUp covers which send failures mean the peer hung up.
//
// They are the Winsock codes for a reset, an aborted, and a shut down connection. The POSIX values
// in syscall do not count because Winsock never returns them.
func TestHungUp(t *testing.T) {
	t.Parallel()

	for errno, want := range map[syscall.Errno]bool{
		windows.WSAECONNRESET:   true,
		windows.WSAECONNABORTED: true,
		windows.WSAESHUTDOWN:    true,
		windows.WSAETIMEDOUT:    false,
		windows.WSAECONNREFUSED: false,
		syscall.ECONNRESET:      false,
	} {
		err := &net.OpError{Op: "write", Net: "unix", Err: os.NewSyscallError("wsasend", errno)}
		assert.Equal(t, want, hungUp(err), errno.Error())
	}
}

// TestRefused covers which connect failures mean nobody listens on the socket.
func TestRefused(t *testing.T) {
	t.Parallel()

	for errno, want := range map[syscall.Errno]bool{
		windows.WSAECONNREFUSED: true,
		windows.WSAENETDOWN:     true,
		windows.WSAEINVAL:       true,
		windows.WSAECONNRESET:   false,
		syscall.ECONNREFUSED:    false,
	} {
		err := &net.OpError{Op: "dial", Net: "unix", Err: os.NewSyscallError("connectex", errno)}
		assert.Equal(t, want, refused(err), errno.Error())
	}
}
