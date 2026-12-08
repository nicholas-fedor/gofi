// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package rig

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui"
)

// Attached is the TUI running in a bubbletea program on a pseudo-terminal, as gofi serve runs it
// on a terminal that attaches.
//
// The program runs its commands itself on goroutines of its own. It hands the TUI every message
// through the filter the program takes from the TUI.
type Attached struct {
	// tb is the test the program serves.
	tb testing.TB
	// controller is the controlling side of the pseudo-terminal, which the test types on and
	// whose output is drained.
	controller *os.File
	// side is the terminal the program runs on.
	side *os.File
	// cancel ends the program's context.
	cancel context.CancelFunc
	// result is the program's result, set before ended closes.
	result error
	// ended is closed once the program ends.
	ended chan struct{}
	// drained is closed once the program's output is drained.
	drained chan struct{}
	// written is what the program wrote so far.
	written bytes.Buffer
	// mu guards written.
	mu sync.Mutex
}

// stillPlayback is a playback controller that hands out no snapshots.
type stillPlayback struct{}

// Bounds of an [Attached] TUI.
const (
	// attachedWidth is the terminal's width in cells.
	attachedWidth = 120
	// attachedHeight is the terminal's height in cells.
	attachedHeight = 36
	// reportShare is the divisor of the time left before the test's deadline that gives the part
	// a wait for the program leaves the test to report a failure and clean up.
	reportShare = 10
	// altScreen is what the program writes as it takes the alternate screen.
	altScreen = "\x1b[?1049h"
	// readSize is how many bytes of the program's output one read takes at most.
	readSize = 4096
	// writtenPoll is how often a wait for the program's output reads it.
	writtenPoll = 10 * time.Millisecond
)

// The still playback serves the program as its playback snapshots.
var _ playback.Subscriber = stillPlayback{}

// errPanicked ends an attach whose run panicked. The test's wait reports it with the panic.
var errPanicked = errors.New("the program panicked")

// Attach runs the TUI with [tui.Run] in a program on a new pseudo-terminal of 120 by 36 cells
// until it quits or ctx ends, as a detach ends it.
//
// The program hears the playback snapshots of [Config.States], or none. A rig runs one program at
// a time, and the test does not step the rig while it runs. The terminal is in raw mode, as a
// terminal that attaches is. [Attached.Wait] ends every attach, and a test that fails before it
// still closes the terminal as it ends. Attach is called outside a testing/synctest bubble,
// because the program watches the process's signals and a bubble refuses that. Its timers run on
// the real clock.
//
// Parameters:
//   - ctx: the program's context, which detaches the program as it ends.
//
// Returns:
//   - *Attached: the running program.
func (r *Rig) Attach(ctx context.Context) *Attached {
	r.tb.Helper()

	states := r.states
	if states == nil {
		states = stillPlayback{}
	}

	return attach(ctx, r.tb, func(ctx context.Context, hosted *tty.Terminal) error {
		return tui.Run(ctx, r.model, states, hosted)
	})
}

// Type types text on the terminal byte for byte, such as Q, a carriage return for enter or \x03
// for ctrl+c.
//
// It types once the program has taken the alternate screen, as a user types on a screen the TUI
// drew. It fails the test when that does not happen before the test nears its deadline.
//
// Parameters:
//   - text: the text.
func (a *Attached) Type(text string) {
	a.tb.Helper()

	a.waitWritten(altScreen)

	_, err := a.controller.WriteString(text)
	require.NoError(a.tb, err)
}

// Wait waits for the program to end and closes the terminal.
//
// A program that has not ended as the test nears its deadline fails the test and is detached. A
// test run without a deadline waits until the program ends.
//
// Returns:
//   - error: the program's result, nil for a clean quit.
func (a *Attached) Wait() error {
	a.tb.Helper()

	select {
	case <-a.ended:
	case <-a.patience():
		a.cancel()
		<-a.ended

		a.tb.Errorf("the program does not end until it is detached")
	}

	a.cancel()

	closed := errors.Join(a.side.Close(), a.controller.Close())
	<-a.drained

	require.NoError(a.tb, closed)

	return a.result
}

// drain reads what the program writes until the terminal closes, and keeps it.
func (a *Attached) drain() {
	defer close(a.drained)

	var buf [readSize]byte

	for {
		n, err := a.controller.Read(buf[:])

		a.mu.Lock()

		_, _ = a.written.Write(buf[:n])
		a.mu.Unlock()

		if err != nil {
			return
		}
	}
}

// patience returns a channel that delivers a value when a wait for the program is to give up,
// before the test's deadline.
//
// The wait keeps a tenth of the time left for the test to report the failure and clean up. A slow
// host only makes the program slower, so a wait bound by the test's own deadline fails only a
// program that would not finish within the test's time.
//
// Returns:
//   - <-chan [time.Time]: the channel, or nil for a test run without a deadline. A nil channel
//     never delivers a value.
func (a *Attached) patience() <-chan time.Time {
	timed, ok := a.tb.(interface{ Deadline() (time.Time, bool) })
	if !ok {
		return nil
	}

	deadline, set := timed.Deadline()
	if !set {
		return nil
	}

	left := time.Until(deadline)

	return time.After(left - left/reportShare)
}

// waitWritten waits until the program has written text, such as a window title or the sequence
// that takes the alternate screen.
//
// It fails the test when the program ends without writing it, with the program's result. It also
// fails the test when the program has not written it as the test nears its deadline. A test run
// without a deadline waits until the program writes it or ends.
//
// Parameters:
//   - text: the text.
func (a *Attached) waitWritten(text string) {
	a.tb.Helper()

	deadline := a.patience()
	poll := time.NewTicker(writtenPoll)

	defer poll.Stop()

	for !a.wrote(text) {
		select {
		case <-a.ended:
			if !a.wrote(text) {
				require.Failf(a.tb, "the program ended", "before it wrote %q, with %v", text, a.result)
			}

			return
		case <-deadline:
			require.Failf(a.tb, "the program does not write", "%q", text)
		case <-poll.C:
		}
	}
}

// wrote reports whether the program has written text so far.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - bool: whether it has.
func (a *Attached) wrote(text string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return bytes.Contains(a.written.Bytes(), []byte(text))
}

// attach runs a program on a new pseudo-terminal of 120 by 36 cells, as [Rig.Attach] does.
//
// A run that panics ends the attach with an error that wraps the panic. [Attached.Wait] returns
// the error, and the test fails on its own assertion.
//
// Parameters:
//   - ctx: the program's context, which detaches the program as it ends.
//   - tb: the test the program serves.
//   - run: runs the program on the terminal until it quits or ctx ends, such as [tui.Run] or
//     the attach of a host.
//
// Returns:
//   - *Attached: the running program.
func attach(ctx context.Context, tb testing.TB, run func(ctx context.Context, on *tty.Terminal) error) *Attached {
	tb.Helper()

	ptmx, side, err := pty.Open()
	require.NoError(tb, err)

	err = pty.Setsize(ptmx, &pty.Winsize{Rows: attachedHeight, Cols: attachedWidth, X: 0, Y: 0})
	require.NoError(tb, err)

	_, err = term.MakeRaw(int(side.Fd()))
	require.NoError(tb, err)

	controller, err := pollable(ptmx)
	require.NoError(tb, err)

	tb.Cleanup(func() {
		_ = side.Close()
		_ = controller.Close()
	})

	ctx, cancel := context.WithCancel(ctx)
	tb.Cleanup(cancel)

	attached := &Attached{
		tb: tb, controller: controller, side: side, cancel: cancel, result: nil, ended: make(chan struct{}),
		drained: make(chan struct{}), written: bytes.Buffer{}, mu: sync.Mutex{},
	}

	go attached.drain()

	hosted := &tty.Terminal{
		In: side, Out: side, Resized: nil, Env: []string{"TERM=xterm-256color"},
		Size: tty.Size{Width: attachedWidth, Height: attachedHeight},
	}

	go func() {
		defer close(attached.ended)

		defer func() {
			if panicked := recover(); panicked != nil {
				attached.result = fmt.Errorf("%w: %v", errPanicked, panicked)
			}
		}()

		attached.result = run(ctx, hosted)
	}()

	return attached
}

// pollable returns a file in place of blocking that the runtime polls, so closing it ends a read
// in progress.
//
// The file passed in is closed. Calling [os.File.Fd] on the returned file would make that file
// block again.
//
// Parameters:
//   - blocking: the file, which blocks.
//
// Returns:
//   - *[os.File]: the file that is polled.
//   - error: the failure to copy the descriptor.
func pollable(blocking *os.File) (*os.File, error) {
	name := blocking.Name()

	fd, err := unix.Dup(int(blocking.Fd()))
	closed := blocking.Close()

	if err != nil {
		return nil, fmt.Errorf("poll %s: %w", name, errors.Join(err, closed))
	}

	err = errors.Join(unix.SetNonblock(fd, true), closed)
	if err != nil {
		return nil, fmt.Errorf("poll %s: %w", name, errors.Join(err, unix.Close(fd)))
	}

	return os.NewFile(uintptr(fd), name), nil
}

// Subscribe returns a subscription that is closed at once.
//
// Returns:
//   - <-chan playback.State: the closed subscription.
//   - error: nil.
func (stillPlayback) Subscribe(context.Context) (<-chan playback.State, error) {
	states := make(chan playback.State)
	close(states)

	return states, nil
}
