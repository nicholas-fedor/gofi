// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty/ttytest"
	"github.com/nicholas-fedor/gofi/internal/prompt"
)

// Errors the tests give.
var (
	// errFull is the failure of a writer with no room.
	errFull = errors.New("disk full")
	// errNeedsYes is the refusal without a terminal.
	errNeedsYes = errors.New("pass --yes")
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

// TestYes covers --yes answering yes.
func TestYes(t *testing.T) {
	t.Parallel()

	yes, err := answerYes(t.Context(), "Delete? ")
	require.NoError(t, err)
	assert.True(t, yes)
}

// TestTerminal covers asking without a terminal, which refuses rather than read an answer.
func TestTerminal(t *testing.T) {
	t.Parallel()

	piped, err := os.Create(filepath.Join(t.TempDir(), "answers"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = piped.Close() })

	var asked bytes.Buffer

	_, err = terminal(piped, &asked, errNeedsYes)(t.Context(), "Delete? ")
	require.ErrorIs(t, err, errNeedsYes)
	assert.Empty(t, asked.String(), "nothing is asked without a terminal")
}

// answered returns the prompt of a terminal on which the answer is typed.
//
// Parameters:
//   - t: the test.
//   - typed: what is typed, after which the input ends.
//   - out: where the question goes.
//
// Returns:
//   - *prompt.Prompt: the prompt.
func answered(t *testing.T, typed string, out io.Writer) *prompt.Prompt {
	t.Helper()

	in, keyboard, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = in.Close() })

	_, err = keyboard.WriteString(typed)
	require.NoError(t, err)
	require.NoError(t, keyboard.Close())

	return prompt.New(in, out)
}

// TestTerminalAsks covers asking on a terminal, and ctrl+c there, which is no answer and so confirms
// nothing.
func TestTerminalAsks(t *testing.T) {
	t.Parallel()

	side, keyboard := ttytest.Open(t)
	confirm := terminal(side, side, errNeedsYes)

	_, err := keyboard.WriteString("y\n")
	require.NoError(t, err)

	yes, err := confirm(t.Context(), "Delete? ")
	require.NoError(t, err)
	assert.True(t, yes)

	ctx, cancel := context.WithCancel(t.Context())
	timer := time.AfterFunc(10*time.Millisecond, cancel)

	defer timer.Stop()

	yes, err = confirm(ctx, "Delete? ")
	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, yes)
}

// TestAsk covers reading an answer. y and yes in any case, with spaces around them, are yes.
// Anything else, or no answer at all, is no.
func TestAsk(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]bool{
		"y\n": true, " YES \n": true, "Yes": true, "n\n": false, "\n": false, "": false, "yeah\n": false,
	} {
		var out bytes.Buffer

		got, err := ask(t.Context(), answered(t, input, &out), "Delete? ")
		require.NoError(t, err)
		assert.Equal(t, want, got, "%q", input)
		assert.Equal(t, "Delete? ", out.String())
	}

	_, err := ask(t.Context(), answered(t, "y\n", failingWriter{}), "Delete? ")
	require.ErrorIs(t, err, errFull)
}

// TestFlagsBind covers --yes and its shorthand -y, which are off by default, with help that starts
// with what the command does.
func TestFlagsBind(t *testing.T) {
	t.Parallel()

	var flags Flags

	set := pflag.NewFlagSet("delete", pflag.ContinueOnError)
	flags.Bind(set, "Delete")

	yes := set.Lookup("yes")
	require.NotNil(t, yes)
	assert.Equal(t, "y", yes.Shorthand)
	assert.Equal(t, "false", yes.DefValue)
	assert.Equal(t, "Delete without asking", yes.Usage)

	require.NoError(t, set.Parse([]string{"-y"}))
	assert.True(t, flags.Yes)
}

// TestFlagsFunc covers the confirmation --yes picks. With it, every question gets yes. Without it,
// the terminal answers, and the confirmation refuses where there is none.
func TestFlagsFunc(t *testing.T) {
	t.Parallel()

	in, err := os.Create(filepath.Join(t.TempDir(), "answers"))
	require.NoError(t, err)

	defer in.Close()

	yes, err := (&Flags{Yes: true}).Func(in, &bytes.Buffer{}, errNeedsYes)(t.Context(), "Delete?")
	require.NoError(t, err)
	assert.True(t, yes)

	_, err = (&Flags{Yes: false}).Func(in, &bytes.Buffer{}, errNeedsYes)(t.Context(), "Delete?")
	require.ErrorIs(t, err, errNeedsYes)
}
