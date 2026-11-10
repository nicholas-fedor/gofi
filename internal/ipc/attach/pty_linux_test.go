// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package attach

import (
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// ptyPaired reports whether side is the terminal that control controls. It asks the kernel for
// the number of control's terminal and compares /dev/pts/ and that number with side's name.
//
// Parameters:
//   - t: the test, failed when the kernel cannot be asked.
//   - control: the controlling side of the pseudo-terminal.
//   - side: the terminal side pty.Open returned with it.
//
// Returns:
//   - bool: whether the two sides belong to one pseudo-terminal.
func ptyPaired(t *testing.T, control, side *os.File) bool {
	t.Helper()

	conn, err := control.SyscallConn()
	require.NoError(t, err)

	var (
		number   uint32
		ioctlErr error
	)

	err = conn.Control(func(fd uintptr) {
		number, ioctlErr = unix.IoctlGetUint32(int(fd), unix.TIOCGPTN)
	})
	require.NoError(t, err)
	require.NoError(t, ioctlErr)

	return side.Name() == "/dev/pts/"+strconv.FormatUint(uint64(number), 10)
}

// TestPtyPaired covers telling the two sides of one pseudo-terminal from the sides of two.
func TestPtyPaired(t *testing.T) {
	t.Parallel()

	side, control := ptyTerminal(t)
	otherSide, otherControl := ptyTerminal(t)

	assert.True(t, ptyPaired(t, control, side))
	assert.True(t, ptyPaired(t, otherControl, otherSide))
	assert.False(t, ptyPaired(t, control, otherSide))
	assert.False(t, ptyPaired(t, otherControl, side))
}
