// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/prompt"
)

// errGivenUp is why a test's terminal has to be given up.
var errGivenUp = errors.New("given up")

// TestHandOver covers what a function gets while it has the terminal, which is the terminal's input
// and output. Its context ends once the terminal has to be given up, and says why. What the function
// returns is the outcome.
func TestHandOver(t *testing.T) {
	t.Parallel()

	reader, _ := piped(t)
	ctx, giveUp := context.WithCancelCause(t.Context())
	in, out := newInput(ctx, reader.file), &bytes.Buffer{}

	handed := &handover{ctx: t.Context(), in: os.Stdin, out: os.Stdout, run: func(
		ctx context.Context, gotIn prompt.Input, gotOut io.Writer,
	) error {
		assert.Same(t, in, gotIn)
		assert.Same(t, out, gotOut)
		giveUp(errGivenUp)
		<-ctx.Done()

		return context.Cause(ctx)
	}}

	handed.SetStdin(in)
	handed.SetStdout(out)
	handed.SetStderr(nil)

	require.ErrorIs(t, handed.Run(), errGivenUp)
}

// TestHandOverGivenUp covers a terminal that has to be given up before the function gets it. The
// function starts with a context that has ended.
func TestHandOverGivenUp(t *testing.T) {
	t.Parallel()

	reader, _ := piped(t)
	ctx, giveUp := context.WithCancelCause(t.Context())

	giveUp(errGivenUp)

	handed := &handover{ctx: t.Context(), in: newInput(ctx, reader.file), out: io.Discard, run: func(
		ctx context.Context, _ prompt.Input, _ io.Writer,
	) error {
		return context.Cause(ctx)
	}}

	require.ErrorIs(t, handed.Run(), errGivenUp)
}

// TestHandOverInput covers the input of a function that gets a file, and of one that gets a reader
// with no file, which reads gofi's own input.
func TestHandOverInput(t *testing.T) {
	t.Parallel()

	reader, _ := piped(t)
	own, file := os.Stdin, reader.file

	for given, want := range map[io.Reader]*os.File{file: file, strings.NewReader("ignored"): own} {
		handed := &handover{ctx: t.Context(), in: own, out: io.Discard, run: func(
			_ context.Context, got prompt.Input, _ io.Writer,
		) error {
			assert.Same(t, want, got)

			return nil
		}}

		handed.SetStdin(given)
		require.NoError(t, handed.Run())
	}
}
