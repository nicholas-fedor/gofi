// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package prompt

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Errors the tests give.
var (
	// errFull is the failure of a writer with no room.
	errFull = errors.New("disk full")
	// errStopped is why a test ends a wait.
	errStopped = errors.New("stopped")
)

// failingWriter fails every write.
type failingWriter struct{}

// Write fails.
//
// Returns:
//   - int: zero.
//   - error: the failure of a full disk.
func (failingWriter) Write([]byte) (int, error) {
	return 0, errFull
}

// piped returns both ends of a pipe, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - in: the end a prompt reads.
//   - script: the end the answers are written to.
func piped(t *testing.T) (in, script *os.File) {
	t.Helper()

	in, script, err := os.Pipe()
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = script.Close()
		_ = in.Close()
	})

	return in, script
}

// TestPromptPiped covers piped answers, one line to a question, whether the answer is hidden or not:
//   - a line ends with a newline, or with a carriage return and a newline.
//   - an empty line is an empty answer.
//   - an answer longer than one read arrives whole.
//   - the last line counts without a newline.
//   - the next question gets no answer.
func TestPromptPiped(t *testing.T) {
	t.Parallel()

	in, script := piped(t)
	long := strings.Repeat("long", chunkSize)

	written := make(chan error, 1)

	// The answers are written while they are read, since they do not all fit in a pipe on Windows.
	go func() {
		_, err := script.WriteString("first\r\n\nthird\n" + long + "\nlast")

		written <- errors.Join(err, script.Close())
	}()

	var out bytes.Buffer

	asked := New(in, &out)

	assert.False(t, asked.OnTerminal())

	for _, want := range []string{"first", "", "third", long, "last"} {
		ask := asked.Ask
		if want == "third" {
			ask = asked.AskHidden
		}

		got, askErr := ask(t.Context(), "? ")
		require.NoError(t, askErr)
		assert.Equal(t, want, got)
	}

	require.NoError(t, <-written)

	_, err := asked.AskHidden(t.Context(), "? ")
	require.ErrorIs(t, err, ErrNoAnswer)
	assert.Equal(t, strings.Repeat("? ", 6), out.String(), "a script gets the questions and no more")
}

// TestPromptEnds covers a pipe whose writer never closes it. An answer longer than one read arrives
// without the end of the input. The wait for the next one ends with its context, and says why. A question
// after that fails and is not written.
func TestPromptEnds(t *testing.T) {
	t.Parallel()

	in, script := piped(t)
	long := strings.Repeat("x", chunkSize*3/2)

	_, err := script.WriteString(long + "\n")
	require.NoError(t, err)

	var out bytes.Buffer

	asked := New(in, &out)

	got, err := asked.Ask(t.Context(), "One? ")
	require.NoError(t, err)
	assert.Equal(t, long, got)

	ctx, cancel := context.WithCancelCause(t.Context())
	timer := time.AfterFunc(10*time.Millisecond, func() { cancel(errStopped) })

	defer timer.Stop()

	_, err = asked.Ask(ctx, "Two? ")
	require.ErrorIs(t, err, errStopped)

	_, err = asked.AskHidden(ctx, "Three? ")
	require.ErrorIs(t, err, errStopped)
	assert.Equal(t, "One? Two? ", out.String())
}

// TestPromptFails covers a question that cannot be written and an input that cannot be read.
func TestPromptFails(t *testing.T) {
	t.Parallel()

	in, _ := piped(t)

	_, err := New(in, failingWriter{}).Ask(t.Context(), "? ")
	require.ErrorIs(t, err, errFull)

	require.NoError(t, in.Close())

	_, err = New(in, &bytes.Buffer{}).Ask(t.Context(), "? ")
	require.ErrorIs(t, err, os.ErrClosed)
}

// TestReadHiddenFails covers a hidden answer from an input that is no terminal, whose modes cannot be
// read.
func TestReadHiddenFails(t *testing.T) {
	t.Parallel()

	in, _ := piped(t)

	_, err := readHidden(t.Context(), in)
	require.ErrorContains(t, err, "read the terminal modes")
}

// TestErase covers the control characters a terminal leaves in a line. An enter pressed while the TUI
// still had the terminal is no part of the passphrase, and a backspace erases the whole character before
// it, if any.
func TestErase(t *testing.T) {
	t.Parallel()

	for line, want := range map[string]string{
		"": "", "secret": "secret", "\rsecret": "secret", "\r\rsec\rret": "secret", "\bsecx\bret": "secret",
		"x\r\bsecret": "secret", "sé\becret": "secret", "🔑\b\bsecret": "secret",
	} {
		assert.Equal(t, want, string(erase([]byte(line))), "%q", line)
	}
}
