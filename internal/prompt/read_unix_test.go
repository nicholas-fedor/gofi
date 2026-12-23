// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package prompt

import (
	"bufio"
	"context"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty/ttytest"
)

// modesTimeout is how long a terminal has to change its modes.
const modesTimeout = 10 * time.Second

// echoes reports whether a terminal shows what is typed.
//
// Parameters:
//   - t: the test.
//   - terminal: the terminal.
//
// Returns:
//   - bool: whether it does.
func echoes(t *testing.T, terminal *os.File) bool {
	t.Helper()

	modes, err := unix.IoctlGetTermios(int(terminal.Fd()), getModes)
	require.NoError(t, err)

	return modes.Lflag&unix.ECHO != 0
}

// typeHidden types on a terminal once it no longer shows what is typed.
//
// Parameters:
//   - t: the test.
//   - terminal: the terminal side, which a prompt hides.
//   - keyboard: the controlling side.
//   - keys: what to type.
func typeHidden(t *testing.T, terminal, keyboard *os.File, keys string) {
	t.Helper()

	assert.Eventually(t, func() bool { return !echoes(t, terminal) }, modesTimeout, time.Millisecond)

	_, err := keyboard.WriteString(keys)
	assert.NoError(t, err)
}

// TestAskHidden covers answers typed on a terminal, which shows none of them and shows what is typed
// again afterwards:
//   - an answer.
//   - an answer with a backspace the terminal does not erase with.
//   - ctrl+d, which is no answer.
func TestAskHidden(t *testing.T) {
	t.Parallel()

	tests := []struct {
		wantErr error
		name    string
		keys    string
		want    string
	}{
		{name: "answer", keys: "secret\n", want: "secret", wantErr: nil},
		{name: "backspace", keys: "\bsecx\bret\n", want: "secret", wantErr: nil},
		{name: "ctrl+d", keys: "\x04", want: "", wantErr: ErrNoAnswer},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			terminal, keyboard := ttytest.Open(t)
			asked := New(terminal, terminal)

			assert.True(t, asked.OnTerminal())

			typed := make(chan struct{})

			go func() {
				defer close(typed)

				typeHidden(t, terminal, keyboard, tt.keys)
			}()

			got, err := asked.AskHidden(t.Context(), "Passphrase: ")
			<-typed

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			assert.True(t, echoes(t, terminal))
			ttytest.Shows(t, keyboard, "Passphrase: \r\n")
		})
	}
}

// TestAskHiddenEnds covers a wait for a hidden answer that ends with its context, halfway through the
// answer and with the question not read yet. The terminal shows what is typed again, and what was typed
// does not reach the next program that reads the terminal.
func TestAskHiddenEnds(t *testing.T) {
	t.Parallel()

	terminal, keyboard := ttytest.Open(t)
	ctx, cancel := context.WithCancelCause(t.Context())

	go func() {
		typeHidden(t, terminal, keyboard, "half")
		cancel(errStopped)
	}()

	_, err := New(terminal, terminal).AskHidden(ctx, "Passphrase: ")
	require.ErrorIs(t, err, errStopped)
	assert.True(t, echoes(t, terminal))

	_, err = keyboard.WriteString("ls\n")
	require.NoError(t, err)

	line, err := bufio.NewReader(terminal).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "ls\n", line)
	ttytest.Shows(t, keyboard, "Passphrase: \r\nls\r\n")
}

// TestAskHiddenTooLong covers an answer longer than a terminal keeps, which is refused rather than cut
// short. An answer one byte below the limit is taken whole.
func TestAskHiddenTooLong(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "linux" {
		t.Skip("only Linux keeps lines this long")
	}

	for size, want := range map[int]error{lineLimit - 1: nil, lineLimit: errTooLong, 2 * lineLimit: errTooLong} {
		terminal, keyboard := ttytest.Open(t)

		go typeHidden(t, terminal, keyboard, strings.Repeat("x", size)+"\n")

		got, err := New(terminal, io.Discard).AskHidden(t.Context(), "Passphrase: ")
		require.ErrorIs(t, err, want, "%d bytes", size)

		if want == nil {
			assert.Len(t, got, size)
		}
	}
}

// TestAskOnTerminal covers an answer the terminal shows as it is typed, and a wait that ends with its
// context, after which the terminal is on a new line.
func TestAskOnTerminal(t *testing.T) {
	t.Parallel()

	terminal, keyboard := ttytest.Open(t)
	asked := New(terminal, terminal)

	_, err := keyboard.WriteString("yes\n")
	require.NoError(t, err)
	ttytest.Shows(t, keyboard, "yes\r\n")

	got, err := asked.Ask(t.Context(), "Delete? ")
	require.NoError(t, err)
	assert.Equal(t, "yes", got)
	ttytest.Shows(t, keyboard, "Delete? ")

	ctx, cancel := context.WithCancelCause(t.Context())
	timer := time.AfterFunc(10*time.Millisecond, func() { cancel(errStopped) })

	defer timer.Stop()

	_, err = asked.Ask(ctx, "Delete? ")
	require.ErrorIs(t, err, errStopped)
	ttytest.Shows(t, keyboard, "Delete? \r\n")
}

// TestWaitInputTooManyFiles covers a descriptor past the 1024 the system can wait for.
func TestWaitInputTooManyFiles(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, waitInput(t.Context(), unix.FD_SETSIZE), errTooManyFiles)
}
