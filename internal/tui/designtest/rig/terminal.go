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
	// done delivers the program's result.
	done chan error
	// drawn is closed once the program takes the alternate screen.
	drawn chan struct{}
	// drained is closed once the program's output is drained.
	drained chan struct{}
}

// stillPlayback is a playback controller that hands out no snapshots.
type stillPlayback struct{}

// Bounds of an [Attached] TUI.
const (
	// attachedWidth is the terminal's width in cells.
	attachedWidth = 120
	// attachedHeight is the terminal's height in cells.
	attachedHeight = 36
	// attachedTimeout bounds each wait for the program, to draw or to end.
	attachedTimeout = 10 * time.Second
	// altScreen is what the program writes as it takes the alternate screen.
	altScreen = "\x1b[?1049h"
	// readSize is how many bytes of the program's output one read takes at most.
	readSize = 4096
)

// The still playback serves the program as its playback snapshots.
var _ playback.Subscriber = stillPlayback{}

// Attach runs the TUI with [tui.Run] in a program on a new pseudo-terminal of 120 by 36 cells
// until it quits or [Attached.Detach] ends it.
//
// The program hears no playback snapshots. A rig runs one program at a time, and the test does
// not step the rig while it runs. The terminal is in raw mode, as a terminal that attaches is.
// [Attached.Wait] ends every attach, and a test that fails before it still closes the terminal as
// it ends. Attach is called outside a testing/synctest bubble, because the program watches the
// process's signals and a bubble refuses that. Its timers run on the real clock.
//
// Returns:
//   - *Attached: the running program.
func (r *Rig) Attach() *Attached {
	r.tb.Helper()

	ptmx, side, err := pty.Open()
	require.NoError(r.tb, err)

	err = pty.Setsize(ptmx, &pty.Winsize{Rows: attachedHeight, Cols: attachedWidth, X: 0, Y: 0})
	require.NoError(r.tb, err)

	_, err = term.MakeRaw(int(side.Fd()))
	require.NoError(r.tb, err)

	controller, err := pollable(ptmx)
	require.NoError(r.tb, err)

	r.tb.Cleanup(func() {
		_ = side.Close()
		_ = controller.Close()
	})

	ctx, cancel := context.WithCancel(r.tb.Context())
	r.tb.Cleanup(cancel)

	attached := &Attached{
		tb: r.tb, controller: controller, side: side, cancel: cancel,
		done: make(chan error, 1), drawn: make(chan struct{}), drained: make(chan struct{}),
	}

	go attached.drain()

	hosted := &tty.Terminal{
		In: side, Out: side, Resized: nil, Env: []string{"TERM=xterm-256color"},
		Size: tty.Size{Width: attachedWidth, Height: attachedHeight},
	}

	go func() { attached.done <- tui.Run(ctx, r.model, stillPlayback{}, hosted) }()

	return attached
}

// Detach ends the program's context, as when another terminal takes the TUI over or gofi stops.
func (a *Attached) Detach() {
	a.cancel()
}

// Type types text on the terminal byte for byte, such as Q, a carriage return for enter or \x03
// for ctrl+c.
//
// It types once the program has taken the alternate screen, as a user types on a screen the TUI
// drew. It fails the test when that takes more than 10 seconds.
//
// Parameters:
//   - text: the text.
func (a *Attached) Type(text string) {
	a.tb.Helper()

	select {
	case <-a.drawn:
	case <-time.After(attachedTimeout):
		require.Fail(a.tb, "the program does not take the alternate screen")
	}

	_, err := a.controller.WriteString(text)
	require.NoError(a.tb, err)
}

// Wait waits for the program to end and closes the terminal.
//
// A program that has not ended after 10 seconds fails the test and is detached.
//
// Returns:
//   - error: the program's result, nil for a clean quit.
func (a *Attached) Wait() error {
	a.tb.Helper()

	var err error

	select {
	case err = <-a.done:
	case <-time.After(attachedTimeout):
		a.cancel()

		err = <-a.done

		a.tb.Errorf("the program does not end until it is detached")
	}

	a.cancel()

	closed := errors.Join(a.side.Close(), a.controller.Close())
	<-a.drained

	require.NoError(a.tb, closed)

	return err
}

// drain reads what the program writes until the terminal closes, and tells when the program
// takes the alternate screen.
func (a *Attached) drain() {
	defer close(a.drained)

	var (
		buf  [readSize]byte
		tail []byte
	)

	drawn := false

	for {
		n, err := a.controller.Read(buf[:])

		if !drawn {
			tail = append(tail, buf[:n]...)
			drawn = bytes.Contains(tail, []byte(altScreen))

			if drawn {
				close(a.drawn)
			} else if keep := len(altScreen) - 1; len(tail) > keep {
				tail = tail[len(tail)-keep:]
			}
		}

		if err != nil {
			return
		}
	}
}

// pollable returns a file in place of blocking that the runtime polls, so closing it ends a read
// in progress.
//
// blocking is closed. Calling Fd on the file it returns would make it block again.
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
