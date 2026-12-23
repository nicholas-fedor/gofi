// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package terminal

import (
	"bytes"
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// output is an attached terminal's output, whose writes end once the program has to give the terminal up.
//
// A write blocks while the terminal takes no more, such as that of a terminal emulator that hangs. The
// program could then not stop, and gofi serve would never let go of the terminal.
//
// It stays a file to the program, which reads the terminal's size through its descriptor.
type output struct {
	// ctx ends once the program has to give the terminal up.
	ctx context.Context //nolint:containedctx // A writer takes no context.
	// file is the terminal.
	file *os.File
	// mu lets one write through at a time, and guards stalled.
	mu sync.Mutex
	// stalled reports whether a write was given up.
	stalled bool
}

// stallTime is how long a write may take once the program has to give the terminal up. The program needs
// the rest of [tty.LeaveTime] to stop.
const stallTime = tty.LeaveTime / 2

// errStalled is returned for a write to a terminal that takes no more.
var errStalled = errors.New("the terminal takes no output")

// newOutput returns the output of an attached terminal.
//
// Parameters:
//   - ctx: ends once the program has to give the terminal up.
//   - file: the terminal. The caller closes it.
//
// Returns:
//   - *output: the output.
func newOutput(ctx context.Context, file *os.File) *output {
	return &output{ctx: ctx, file: file, mu: sync.Mutex{}, stalled: false}
}

// Close closes the terminal.
//
// Returns:
//   - error: the close failure.
func (o *output) Close() error {
	return o.file.Close() //nolint:wrapcheck // The file names itself in its failures.
}

// Fd returns the terminal's descriptor.
//
// Returns:
//   - uintptr: the descriptor.
func (o *output) Fd() uintptr {
	return o.file.Fd()
}

// Read reads from the terminal.
//
// Parameters:
//   - buf: takes the bytes read.
//
// Returns:
//   - int: how many bytes were read.
//   - error: the read failure, bare as the terminal gave it.
func (o *output) Read(buf []byte) (int, error) {
	return o.file.Read(buf) //nolint:wrapcheck // A reader hands on a bare io.EOF.
}

// Write writes to the terminal. Once the program has to give the terminal up, it waits up to a second for
// the terminal to take the bytes. Every write after one that waited in vain fails at once.
//
// A write given up is left to end with the terminal, which may still show its bytes.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - int: how many bytes were written, which is 0 for a write given up.
//   - error: the write failure, or that the terminal takes no output.
func (o *output) Write(data []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.stalled {
		return 0, errStalled
	}

	type outcome struct {
		err     error
		written int
	}

	done := make(chan outcome, 1)
	// The caller may change its bytes once this returns, which can be before the terminal took them.
	kept := bytes.Clone(data)

	go func() {
		written, err := o.file.Write(kept)

		done <- outcome{written: written, err: err}
	}()

	select {
	case got := <-done:
		return got.written, got.err
	case <-o.ctx.Done():
	}

	timer := time.NewTimer(stallTime)
	defer timer.Stop()

	select {
	case got := <-done:
		return got.written, got.err
	case <-timer.C:
		o.stalled = true

		return 0, errStalled
	}
}
