// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e && linux

package terminal

import (
	"os"
	"testing"

	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// TestLineMode covers reading, from the controlling side, the modes the other side's holder sets:
// line editing with echo as a terminal opens, raw as the TUI sets it, and no echo as a passphrase
// prompt sets it, and a closed terminal says why its mode is unknown.
func TestLineMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		set  func(termios *unix.Termios)
		name string
		want string
	}{
		{set: func(*unix.Termios) {}, name: "as it opens", want: "echo"},
		{set: func(termios *unix.Termios) { termios.Lflag &^= unix.ICANON | unix.ECHO }, name: "raw", want: "raw"},
		{set: func(termios *unix.Termios) { termios.Lflag &^= unix.ECHO }, name: "without echo", want: "no echo"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			controller, held := openPty(t)

			termios, err := unix.IoctlGetTermios(int(held.Fd()), unix.TCGETS)
			require.NoError(t, err)

			tt.set(termios)
			require.NoError(t, unix.IoctlSetTermios(int(held.Fd()), unix.TCSETS, termios))
			assert.Equal(t, tt.want, lineMode(controller))
		})
	}

	t.Run("closed", func(t *testing.T) {
		t.Parallel()

		controller, _ := openPty(t)
		require.NoError(t, controller.Close())
		assert.Contains(t, lineMode(controller), "unknown")
	})
}

// openPty opens a pseudo-terminal that the test closes as it ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - controller: the controlling side.
//   - held: the side a program reads and writes.
func openPty(t *testing.T) (controller, held *os.File) {
	t.Helper()

	controller, held, err := pty.Open()
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = held.Close()
		_ = controller.Close()
	})

	return controller, held
}
