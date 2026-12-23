// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ttytest

import (
	"errors"
	"os"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"
)

// paired reports whether side is the terminal that control controls. It asks the kernel for the
// number of control's terminal and compares /dev/pts/ and that number with side's name.
//
// Parameters:
//   - tb: the test, failed when the kernel cannot be asked.
//   - control: the controlling side of the pseudo-terminal.
//   - side: the terminal side opened with it.
//
// Returns:
//   - bool: whether the two sides belong to one pseudo-terminal.
func paired(tb testing.TB, control, side *os.File) bool {
	tb.Helper()

	conn, err := control.SyscallConn()
	if err != nil {
		tb.Fatalf("open the pseudo-terminal's descriptor: %v", err)
	}

	var (
		number   uint32
		ioctlErr error
	)

	err = conn.Control(func(fd uintptr) {
		number, ioctlErr = unix.IoctlGetUint32(int(fd), unix.TIOCGPTN)
	})
	if err != nil || ioctlErr != nil {
		tb.Fatalf("read the pseudo-terminal's number: %v", errors.Join(err, ioctlErr))
	}

	return side.Name() == "/dev/pts/"+strconv.FormatUint(uint64(number), 10)
}
