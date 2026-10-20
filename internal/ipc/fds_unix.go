// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package ipc

import (
	"fmt"
	"net"
	"os"
	"syscall"
)

// Descriptors an attach passes.
const (
	// fdCount is how many descriptors an attach passes: the terminal's input and its output.
	fdCount = 2
	// fdSize is the size of one descriptor in a control message, a C int.
	fdSize = 4
)

// CanAttach reports whether a terminal can open the TUI of gofi serve here, which passes the
// terminal's descriptors over the socket. Unix systems can.
//
// Returns:
//   - bool: true.
func CanAttach() bool {
	return true
}

// sendTerminal passes the terminal's input and output descriptors over a Unix socket, with one
// byte to carry them.
//
// Parameters:
//   - conn: the socket.
//   - in: the terminal's input.
//   - out: the terminal's output.
//
// Returns:
//   - error: the send failure.
func sendTerminal(conn *net.UnixConn, in, out *os.File) error {
	rights := syscall.UnixRights(int(in.Fd()), int(out.Fd()))

	_, _, err := conn.WriteMsgUnix([]byte{0}, rights, nil)
	if err != nil {
		return fmt.Errorf("pass the terminal: %w", err)
	}

	return nil
}

// receiveTerminal takes the terminal's input and output descriptors a client passed with
// sendTerminal.
//
// Parameters:
//   - conn: the socket.
//
// Returns:
//   - in: the terminal's input, which the caller closes.
//   - out: the terminal's output, which the caller closes.
//   - error: the receive failure, or [errNoTerminal] when the message held no terminal.
//
//nolint:nonamedreturns // Same-type returns need names.
func receiveTerminal(conn *net.UnixConn) (in, out *os.File, err error) {
	oob := make([]byte, syscall.CmsgSpace(fdCount*fdSize)) //nolint:makezero // ReadMsgUnix fills it in place.

	_, oobn, flags, _, err := conn.ReadMsgUnix(make([]byte, 1), oob)
	if err != nil {
		return nil, nil, fmt.Errorf("take the terminal: %w", err)
	}

	// A message that carried more descriptors than oob holds arrives truncated, but the
	// descriptors that fit are already open here, so they are parsed to be closed too.
	truncated := flags&syscall.MSG_CTRUNC != 0

	msgs, err := syscall.ParseSocketControlMessage(oob[:oobn])
	if err != nil && truncated {
		return nil, nil, errNoTerminal
	}

	if err != nil {
		return nil, nil, fmt.Errorf("take the terminal: %w", err)
	}

	var fds []int

	for i := range msgs {
		got, rightsErr := syscall.ParseUnixRights(&msgs[i])
		if rightsErr == nil {
			fds = append(fds, got...)
		}
	}

	if truncated || len(fds) != fdCount {
		for _, fd := range fds {
			_ = syscall.Close(fd)
		}

		return nil, nil, errNoTerminal
	}

	return os.NewFile(uintptr(fds[0]), "tty-in"), os.NewFile(uintptr(fds[1]), "tty-out"), nil
}
