// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"bytes"
	"context"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOutputFile covers what an output passes on to its file. A program that has to give the terminal up
// still writes to one that takes the bytes.
func TestOutputFile(t *testing.T) {
	t.Parallel()

	file, err := os.OpenFile(t.TempDir()+"/terminal", os.O_RDWR|os.O_CREATE, 0o600)
	require.NoError(t, err)

	ctx, giveUp := context.WithCancel(t.Context())
	out := newOutput(ctx, file)

	assert.Equal(t, file.Fd(), out.Fd())

	written, err := out.Write([]byte("drawn"))
	require.NoError(t, err)
	assert.Equal(t, 5, written)

	giveUp()

	_, err = out.Write([]byte(" and left"))
	require.NoError(t, err)

	_, err = file.Seek(0, io.SeekStart)
	require.NoError(t, err)

	got := make([]byte, 32)

	read, err := out.Read(got)
	require.NoError(t, err)
	assert.Equal(t, "drawn and left", string(got[:read]))

	_, err = out.Read(got)
	assert.Equal(t, io.EOF, err, "the end of the file is never wrapped")

	require.NoError(t, out.Close())

	_, err = out.Write([]byte("late"))
	require.ErrorIs(t, err, os.ErrClosed)
}

// TestOutputStalled covers a terminal that takes no more, here a pipe nobody reads. The write ends once the
// terminal has to be given up, and the next one fails too. The bytes given up arrive once the terminal goes
// on, as they were when they were written.
func TestOutputStalled(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })
	t.Cleanup(func() { _ = writer.Close() })

	ctx, giveUp := context.WithCancel(t.Context())
	out := newOutput(ctx, writer)

	// A pipe holds 64 KB on Linux and macOS.
	frame := bytes.Repeat([]byte("x"), 1<<20)
	want := bytes.Clone(frame)

	giveUp()

	written, err := out.Write(frame)
	require.ErrorIs(t, err, errStalled)
	assert.Zero(t, written)

	_, err = out.Write([]byte("next"))
	require.ErrorIs(t, err, errStalled)

	clear(frame)

	got := make([]byte, len(want))
	_, err = io.ReadFull(reader, got)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(want, got), "the caller's bytes are its own again once the write returns")
}
