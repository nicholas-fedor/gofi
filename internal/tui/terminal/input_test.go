// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"io"
	"os"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// piped returns an input in front of a pipe, with the pipe's writing end.
//
// Parameters:
//   - t: the test, whose end closes both ends.
//
// Returns:
//   - *input: the input.
//   - *os.File: where the test writes what the terminal sends.
func piped(t *testing.T) (*input, *os.File) {
	t.Helper()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = writer.Close()
		_ = reader.Close()
	})

	return newInput(reader), writer
}

// readParts writes each part to the input's file and reads it back through the input, as a
// terminal's bytes arrive over several reads.
//
// Parameters:
//   - t: the test.
//   - parts: what the terminal sends, a part to a read. An empty part is skipped.
//
// Returns:
//   - string: what the input handed on, joined.
func readParts(t *testing.T, parts ...string) string {
	t.Helper()

	in, writer := piped(t)
	buf := make([]byte, 256)

	var got []byte

	for _, part := range parts {
		if part == "" {
			continue
		}

		_, err := writer.WriteString(part)
		require.NoError(t, err)

		read, err := in.Read(buf)
		require.NoError(t, err)

		got = append(got, buf[:read]...)
	}

	return string(got)
}

// TestInputRead covers what the input hands on of a terminal's bytes. A mouse report in pixels
// keeps its numbers, but for a negative one, which reads as 0. Everything else passes as it came,
// a minus sign outside a mouse report among it.
func TestInputRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// sent is what the terminal sends.
		sent string
		// want is what the input hands on.
		want string
	}{
		{name: "a report inside the window", sent: "\x1b[<32;640;480M", want: "\x1b[<32;640;480M"},
		{name: "left of the window", sent: "\x1b[<32;-12;300M", want: "\x1b[<32;0;300M"},
		{name: "above the window", sent: "\x1b[<32;640;-7M", want: "\x1b[<32;640;0M"},
		{name: "a release past the corner", sent: "\x1b[<0;-12;-300m", want: "\x1b[<0;0;0m"},
		{name: "two reports", sent: "\x1b[<32;-1;5M\x1b[<0;-1;5m", want: "\x1b[<32;0;5M\x1b[<0;0;5m"},
		{name: "typed text", sent: "a-1 m-2", want: "a-1 m-2"},
		{name: "text after a report", sent: "\x1b[<0;-3;5m-9", want: "\x1b[<0;0;5m-9"},
		{name: "another sequence", sent: "\x1b[1;-5A", want: "\x1b[1;-5A"},
		{name: "a report cut short by another", sent: "\x1b[<32;\x1b[<0;-4;5m", want: "\x1b[<32;\x1b[<0;0;5m"},
		{name: "alt and a key", sent: "\x1b<-1", want: "\x1b<-1"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, readParts(t, test.sent))

			for cut := 1; cut < len(test.sent); cut++ {
				assert.Equal(t, test.want, readParts(t, test.sent[:cut], test.sent[cut:]), "cut after %d bytes", cut)
			}
		})
	}
}

// TestInputDecodes covers what the fix is for: the program's decoder reads the reports of a drag
// that left the window as a motion and a release, and as no typed key. Without the input, it reads
// the release's last byte as the m key, which mutes.
func TestInputDecodes(t *testing.T) {
	t.Parallel()

	sent := "\x1b[<32;-12;300M\x1b[<0;-12;300m"

	decode := func(data []byte) []uv.Event {
		var (
			decoder uv.EventDecoder
			events  []uv.Event
		)

		for len(data) > 0 {
			used, event := decoder.Decode(data)
			if used == 0 {
				break
			}

			events = append(events, event)
			data = data[used:]
		}

		return events
	}

	var keys int

	for _, event := range decode([]byte(sent)) {
		if _, typed := event.(uv.KeyPressEvent); typed {
			keys++
		}
	}

	require.Positive(t, keys, "the decoder reads a negative coordinate as typed keys")

	events := decode([]byte(readParts(t, sent)))

	require.Len(t, events, 2)
	assert.IsType(t, uv.MouseMotionEvent{}, events[0])
	assert.IsType(t, uv.MouseReleaseEvent{}, events[1])
}

// TestInputFile covers the input used in place of its file. It returns the file's descriptor and
// name. It writes to the file and closes it. Its read returns a bare end of input.
func TestInputFile(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/terminal"
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	require.NoError(t, err)

	in := newInput(file)

	assert.Equal(t, file.Fd(), in.Fd())
	assert.Equal(t, path, in.Name())
	assert.False(t, readsTerminal(file))

	written, err := in.Write([]byte("typed"))
	require.NoError(t, err)
	assert.Equal(t, 5, written)

	_, err = file.Seek(0, io.SeekStart)
	require.NoError(t, err)

	buf := make([]byte, 16)

	read, err := in.Read(buf)
	require.NoError(t, err)
	assert.Equal(t, "typed", string(buf[:read]))

	_, err = in.Read(buf)
	assert.Equal(t, io.EOF, err, "the end of input is never wrapped")

	require.NoError(t, in.Close())
	require.Error(t, in.Close())
}
