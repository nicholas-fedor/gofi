// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestOnState covers when a session ends:
//   - not while an item opens or plays.
//   - at the end of the queue once something played.
//   - with a failure saying none of the files can be played once the items tried failed to
//     open before anything played.
func TestOnState(t *testing.T) {
	t.Parallel()

	queued := []queue.Entry{{Item: queue.Item{Title: "Angel"}, ID: 1}}
	opening := playback.State{Queue: queued, Current: 1, Status: playback.StatusPlaying, Loading: true}
	heard := playback.State{Queue: queued, Current: 1, Status: playback.StatusPlaying}
	failed := playback.State{Queue: queued, Current: 1, Status: playback.StatusStopped, Err: errors.New("gone")}
	ended := playback.State{Queue: queued, Status: playback.StatusStopped}

	// tests lists the states in turn with whether the last one ends the session and how.
	tests := []struct {
		err    error
		name   string
		states []playback.State
		done   bool
	}{
		{name: "opening", states: []playback.State{ended, opening}},
		{name: "playing", states: []playback.State{opening, heard}},
		{name: "end of the queue", states: []playback.State{opening, heard, ended}, done: true},
		{name: "nothing opened", states: []playback.State{opening, failed}, done: true, err: errNothingPlayable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := &player{out: &bytes.Buffer{}, ctrl: nil, state: playback.State{}, started: false}

			var (
				done bool
				err  error
			)

			for i := range tt.states {
				done, err = p.onState(&tt.states[i])
			}

			assert.Equal(t, tt.done, done)
			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestPlayFilesWithoutFiles covers the refusal of a debug play session whose options name no
// files.
func TestPlayFilesWithoutFiles(t *testing.T) {
	t.Parallel()

	err := playFiles(t.Context(), playOptions{Out: &bytes.Buffer{}})
	require.ErrorIs(t, err, errNoFiles)
}

// TestWithFDKeepsDeadlines guards against File.Fd, which switches a descriptor to blocking mode
// and leaves the key reader stuck in read until the next key press.
func TestWithFDKeepsDeadlines(t *testing.T) {
	t.Parallel()

	r, w, err := os.Pipe()
	require.NoError(t, err)

	defer r.Close()
	defer w.Close()

	_, err = withFD(r, func(int) (*term.State, error) { return &term.State{}, nil })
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
