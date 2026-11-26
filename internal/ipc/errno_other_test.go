// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package ipc

import (
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestHungUp covers which send failures mean the peer hung up.
//
// They are a broken pipe and a reset connection, as the net package wraps them.
func TestHungUp(t *testing.T) {
	t.Parallel()

	for errno, want := range map[syscall.Errno]bool{
		syscall.EPIPE:        true,
		syscall.ECONNRESET:   true,
		syscall.ETIMEDOUT:    false,
		syscall.ECONNREFUSED: false,
	} {
		err := &net.OpError{Op: "write", Net: "unix", Err: os.NewSyscallError("write", errno)}
		assert.Equal(t, want, hungUp(err), errno.Error())
	}
}

// TestRefused covers which connect failures mean nobody listens on the socket.
func TestRefused(t *testing.T) {
	t.Parallel()

	for errno, want := range map[syscall.Errno]bool{
		syscall.ECONNREFUSED: true,
		syscall.ECONNRESET:   false,
	} {
		err := &net.OpError{Op: "dial", Net: "unix", Err: os.NewSyscallError("connect", errno)}
		assert.Equal(t, want, refused(err), errno.Error())
	}
}
