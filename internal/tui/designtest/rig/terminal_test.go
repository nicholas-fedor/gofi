// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package rig

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
)

// TestAttach covers a TUI running in a program on a pseudo-terminal.
//
// A key typed there quits it, and so does a detach. Either way the program ends cleanly and closes
// the terminal. The rig can then run it again.
func TestAttach(t *testing.T) {
	t.Parallel()

	// tests lists how each program ends.
	tests := []struct {
		// end ends the program.
		end func(attached *Attached)
		// name names the case.
		name string
		// stops is how many times the two runs stop gofi serve.
		stops int
	}{
		{name: "ctrl+c", end: func(attached *Attached) { attached.Type("\x03") }, stops: 2},
		{name: "detach", end: (*Attached).Detach, stops: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stops := 0
			r := New(t, &Config{
				Settings: nil, Sources: nil, Options: func(opts *assembly.Options) { opts.Stop = func() { stops++ } },
			})

			for range 2 {
				attached := r.Attach()
				tt.end(attached)
				require.NoError(t, attached.Wait())
			}

			assert.Equal(t, tt.stops, stops, "a typed quit reaches the program's filter")
		})
	}
}

// TestPollable covers a blocking file copied as one the runtime polls.
//
// The original is closed. Closing the copy ends a read in progress, which a blocking file would
// leave waiting.
func TestPollable(t *testing.T) {
	t.Parallel()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, writer.Close()) })

	reader.Fd() // Fd makes the pipe block.

	polled, err := pollable(reader)
	require.NoError(t, err)

	_, err = reader.Read(make([]byte, 1))
	require.ErrorIs(t, err, os.ErrClosed)

	read := make(chan error, 1)

	go func() {
		_, err := polled.Read(make([]byte, 1))
		read <- err
	}()

	require.NoError(t, polled.Close())
	require.ErrorIs(t, <-read, os.ErrClosed)
}

// TestStillPlayback covers the playback the program follows, which hands out no snapshot.
func TestStillPlayback(t *testing.T) {
	t.Parallel()

	states, err := stillPlayback{}.Subscribe(t.Context())
	require.NoError(t, err)

	_, open := <-states
	assert.False(t, open)
}
