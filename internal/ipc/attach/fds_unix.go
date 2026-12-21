// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package attach

import (
	"fmt"
	"net"
	"os"
	"syscall"

	"golang.org/x/term"
)

// Descriptors an attach passes.
const (
	// fdCount is how many descriptors an attach passes, one for the terminal's input and one for
	// its output.
	fdCount = 2
	// fdSize is the size of a C int, of which a control message has one for each descriptor.
	fdSize = 4
)

// CanAttach reports whether a terminal can open the TUI of gofi serve here, which passes the
// terminal's descriptors over the socket, as Unix systems can.
//
// Returns:
//   - bool: true.
func CanAttach() bool {
	return true
}

// sendTerminal passes the terminal's input and output descriptors over a Unix socket, as the
// ancillary data of a one-byte message.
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

// receiveTerminal takes the terminal's input and output descriptors a client passed over the
// socket, which must be terminals.
//
// Parameters:
//   - conn: the socket.
//
// Returns:
//   - in: the terminal's input, which the caller closes.
//   - out: the terminal's output, which the caller closes.
//   - error: the receive failure, or the failure of an attach without a terminal when the message
//     did not bring the two descriptors of a terminal.
//
//nolint:nonamedreturns // Same-type returns need names.
func receiveTerminal(conn *net.UnixConn) (in, out *os.File, err error) {
	oob := make([]byte, syscall.CmsgSpace(fdCount*fdSize)) //nolint:makezero // ReadMsgUnix fills it in place.

	_, oobn, flags, _, err := conn.ReadMsgUnix(make([]byte, 1), oob)
	if err != nil {
		return nil, nil, fmt.Errorf("take the terminal: %w", err)
	}

	// A message with more descriptors than the control buffer has room for arrives truncated. The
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

	return terminalFiles(fds[0], fds[1])
}

// terminalFiles opens the descriptors an attach passed as files, when both are terminals. The TUI
// sets the terminal's modes, so descriptors of anything else are closed and refused.
//
// Parameters:
//   - inFD: the terminal's input.
//   - outFD: the terminal's output.
//
// Returns:
//   - in: the terminal's input, which the caller closes.
//   - out: the terminal's output, which the caller closes.
//   - error: the failure of an attach without a terminal when either is not a terminal.
//
//nolint:nonamedreturns // Same-type returns need names.
func terminalFiles(inFD, outFD int) (in, out *os.File, err error) {
	in, out = os.NewFile(uintptr(inFD), "tty-in"), os.NewFile(uintptr(outFD), "tty-out")

	if !term.IsTerminal(inFD) || !term.IsTerminal(outFD) {
		_ = in.Close()
		_ = out.Close()

		return nil, nil, errNoTerminal
	}

	return in, out, nil
}
