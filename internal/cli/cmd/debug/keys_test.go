// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/term"
)

// TestParseKeys covers the mapping from raw terminal bytes to player keys, including arrow escape
// sequences, ctrl-c, and the bytes the parser skips.
func TestParseKeys(t *testing.T) {
	t.Parallel()

	// tests lists raw inputs and the keys each decodes to, in order.
	tests := []struct {
		name  string
		input string
		want  []key
	}{
		{name: "letters", input: " nbrsq", want: []key{
			keyToggle, keyNext, keyPrev, keyRepeat, keyShuffle, keyQuit,
		}},
		{name: "volume", input: "+=-", want: []key{keyVolumeUp, keyVolumeUp, keyVolumeDown}},
		{name: "arrows", input: "\x1b[A\x1b[B\x1b[C\x1b[D", want: []key{
			keyVolumeUp, keyVolumeDown, keySeekForward, keySeekBack,
		}},
		{name: "ctrl-c", input: "\x03", want: []key{keyQuit}},
		{name: "unknown escape is skipped", input: "\x1b[Zn", want: []key{keyNext}},
		{name: "lone escape", input: "\x1b", want: nil},
		{name: "unknown bytes", input: "xyz", want: nil},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, parseKeys([]byte(tt.input)), tt.name)
	}
}

// keyPipe returns a pipe in place of a terminal, closed when the test ends.
//
// It skips the test on Windows, where a pipe takes no read deadlines and no /dev/tty exists to read keys from.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *os.File: the end the reader reads.
//   - *os.File: the end the test types into.
func keyPipe(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("a Windows pipe takes no read deadlines")
	}

	r, w, err := os.Pipe()
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = r.Close()
		_ = w.Close()
	})

	return r, w
}

// TestReadKeys covers the key reader forwarding a key read from its input and returning an
// error once the input is closed.
func TestReadKeys(t *testing.T) {
	t.Parallel()

	r, w := keyPipe(t)

	keys := make(chan key)
	done := make(chan error, 1)

	go func() { done <- readKeys(t.Context(), r, keys) }()

	_, err := w.WriteString("n")
	require.NoError(t, err)
	assert.Equal(t, keyNext, <-keys)

	require.NoError(t, w.Close())
	require.Error(t, <-done, "a closed input stops the reader")
}

// TestReadKeysStopsOnCancel covers the key reader returning nil soon after its context is
// canceled while no input arrives.
func TestReadKeysStopsOnCancel(t *testing.T) {
	t.Parallel()

	r, _ := keyPipe(t)

	ctx, cancel := context.WithCancel(t.Context())
	keys := make(chan key)
	done := make(chan error, 1)

	go func() { done <- readKeys(ctx, r, keys) }()

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("the reader did not notice cancellation")
	}
}

// TestWithFDKeepsDeadlines guards against File.Fd, which switches a descriptor to blocking mode and
// leaves the key reader stuck in read until the next key press.
func TestWithFDKeepsDeadlines(t *testing.T) {
	t.Parallel()

	r, _ := keyPipe(t)

	_, err := withFD(r, func(int) (*term.State, error) { return &term.State{}, nil })
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- readKeys(ctx, r, make(chan key)) }()

	// Let the reader block in Read before canceling.
	time.Sleep(3 * pollInterval)
	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("the reader is blocked in read")
	}
}
