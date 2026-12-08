// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package rig

import (
	"context"
	"os"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// stateFeed hands each subscriber one playback snapshot, and closes its channel as the
// subscription ends.
type stateFeed struct {
	// st is the snapshot.
	st playback.State
}

// deadlined is a test that tells a deadline of its own.
type deadlined struct {
	testing.TB

	// at is the deadline.
	at time.Time
}

// Deadline returns the deadline.
//
// Returns:
//   - time.Time: the deadline.
//   - bool: true.
func (d deadlined) Deadline() (time.Time, bool) {
	return d.at, true
}

// Subscribe hands the snapshot on a channel that closes as ctx ends.
//
// Parameters:
//   - ctx: the subscription's lifetime.
//
// Returns:
//   - <-chan playback.State: the snapshot.
//   - error: nil.
func (f stateFeed) Subscribe(ctx context.Context) (<-chan playback.State, error) {
	states := make(chan playback.State, 1)
	states <- f.st

	go func() {
		<-ctx.Done()
		close(states)
	}()

	return states, nil
}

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
		{name: "detach", end: func(attached *Attached) { attached.cancel() }, stops: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stops := 0
			r := New(t, &Config{
				Settings: nil, Sources: nil, Options: func(opts *assembly.Options) { opts.Stop = func() { stops++ } },
			})

			for range 2 {
				attached := r.Attach(t.Context())
				tt.end(attached)
				require.NoError(t, attached.Wait())
			}

			assert.Equal(t, tt.stops, stops, "a typed quit reaches the program's filter")
		})
	}
}

// TestProgramFollows covers what reaches the TUI from outside it while a program runs it.
//
// The source registry's listings and the changes made outside the TUI each arrive as their message,
// until the program's context ends. A program that runs the TUI hears the playback snapshots, and
// shows the track that plays.
func TestProgramFollows(t *testing.T) {
	t.Parallel()

	bus := changes.NewBus()
	st := designtest.State()
	r := New(t, &Config{Options: func(opts *assembly.Options) { opts.Events = bus }, States: stateFeed{st: st}})

	ctx, cancel := context.WithCancel(t.Context())
	got := make(chan tea.Msg)
	done := make(chan struct{})

	go func() {
		r.model.Follow(ctx, func(msg tea.Msg) {
			select {
			case got <- msg:
			case <-ctx.Done():
			}
		})
		close(done)
	}()

	// kindOf names the kind of a message the program hears, or "" for one the test ignores.
	kindOf := func(msg tea.Msg) string {
		switch msg := msg.(type) {
		case ask.ListedMsg:
			return "listing"
		case live.SearchMsg:
			if msg.Key == "server:1" {
				return "change"
			}
		default:
			// The settings' messages and other changes are not this test's.
		}

		return ""
	}

	heard := map[string]bool{}

	// hear records the kinds of the messages that arrive until each of the kinds passed in was
	// heard, in any order, and fails the test after 5 seconds.
	hear := func(want ...string) {
		t.Helper()

		deadline := time.After(5 * time.Second)

		for !hasAll(heard, want) {
			select {
			case msg := <-got:
				heard[kindOf(msg)] = true
			case <-deadline:
				require.Failf(t, "no message", "the program hears %v, and heard %v", want, heard)
			}
		}
	}

	hear("listing")

	bus.SearchChanged("server:1", false)
	hear("change")

	cancel()
	<-done

	playing, ok := st.NowPlaying()
	require.True(t, ok)

	attached := r.Attach(t.Context())
	attached.waitWritten(playing.Title)
	attached.cancel()
	require.NoError(t, attached.Wait())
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

	reader.Fd() // Taking the descriptor makes the pipe block.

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

// TestPatience covers how long a wait for the program lasts. A test with a deadline gives up
// before it, and a test without one waits without a limit.
func TestPatience(t *testing.T) {
	t.Parallel()

	deadline, set := t.Deadline()

	timed := &Attached{tb: t}
	if set {
		require.NotNil(t, timed.patience(), "a test with a deadline gives up before it, %v", deadline)
	} else {
		assert.Nil(t, timed.patience(), "a test run without a deadline waits for good")
	}

	untimed := &Attached{tb: struct{ testing.TB }{TB: t}}
	assert.Nil(t, untimed.patience(), "a test that tells no deadline waits for good")
}

// TestPatienceTiming covers when a wait gives up. With 100 ms left before the test's deadline, it
// gives up after 90 ms, which leaves the test 10 ms to report the failure.
func TestPatienceTiming(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		gives := (&Attached{tb: deadlined{TB: t, at: start.Add(100 * time.Millisecond)}}).patience()
		require.NotNil(t, gives)

		time.Sleep(89 * time.Millisecond)
		synctest.Wait()

		select {
		case <-gives:
			require.Fail(t, "the wait gives up before 90 ms")
		default:
		}

		at := <-gives
		assert.Equal(t, 90*time.Millisecond, at.Sub(start), "the wait gives up after 90 ms")
		assert.Less(t, at.Sub(start), 100*time.Millisecond, "and before the deadline")
	})
}

// TestStillPlayback covers the playback the program follows, which hands out no snapshot.
func TestStillPlayback(t *testing.T) {
	t.Parallel()

	states, err := stillPlayback{}.Subscribe(t.Context())
	require.NoError(t, err)

	_, open := <-states
	assert.False(t, open)
}

// hasAll reports whether each of the kinds to hear was heard.
//
// Parameters:
//   - heard: the kinds heard so far.
//   - want: the kinds to hear.
//
// Returns:
//   - bool: whether each was heard.
func hasAll(heard map[string]bool, want []string) bool {
	for _, kind := range want {
		if !heard[kind] {
			return false
		}
	}

	return true
}
