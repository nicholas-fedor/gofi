// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package prompt

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// lineLimit is the length of the longest line Linux keeps. It drops what is typed past that without a
// word. macOS takes less, but it does not take enter either then.
const lineLimit = 4095

// Reasons an answer cannot be read.
var (
	// errTooLong is returned for an answer that may miss its end.
	errTooLong = errors.New("the answer is too long to type, so pipe it in instead")
	// errTooManyFiles is returned when gofi has so many files open that the system cannot wait for
	// one of them.
	errTooManyFiles = errors.New("too many open files to wait for an answer")
)

// readChunk reads what the input has next, waiting for it until ctx ends.
//
// Parameters:
//   - ctx: ends the wait.
//   - in: the input.
//
// Returns:
//   - []byte: the bytes read, at most 1024, which can come with an error.
//   - error: ctx's end, or the bare read failure.
func readChunk(ctx context.Context, in Input) ([]byte, error) {
	err := waitInput(ctx, int(in.Fd()))
	if err != nil {
		return nil, err
	}

	var chunk [chunkSize]byte

	n, err := in.Read(chunk[:])

	return chunk[:n], err //nolint:wrapcheck // The caller looks for a bare io.EOF.
}

// readHidden reads a line from a terminal, which does not show it.
//
// The terminal edits the line and turns ctrl+c into its signal meanwhile, and gets its modes back
// afterwards. What is typed of a line that is never finished is dropped, so it does not reach the
// shell.
//
// Parameters:
//   - ctx: ends the wait for the line.
//   - in: the terminal.
//
// Returns:
//   - []byte: the line without its line ending.
//   - error: [ErrNoAnswer], ctx's end, the failure to set the modes or to read, or a refusal of a line
//     of 4095 bytes or more, which may miss its end.
func readHidden(ctx context.Context, in Input) ([]byte, error) {
	fd := int(in.Fd())

	shown, err := unix.IoctlGetTermios(fd, getModes)
	if err != nil {
		return nil, fmt.Errorf("read the terminal modes: %w", err)
	}

	hidden := *shown

	hidden.Lflag = shown.Lflag&^unix.ECHO | unix.ICANON | unix.ISIG
	hidden.Iflag = shown.Iflag | unix.ICRNL

	err = unix.IoctlSetTermios(fd, setModes, &hidden)
	if err != nil {
		return nil, fmt.Errorf("hide the answer: %w", err)
	}

	answered := false

	//nolint:errcheck // Nothing is left to try on a terminal that refuses its own modes.
	defer func() {
		if answered {
			_ = unix.IoctlSetTermios(fd, setModes, shown)
		} else {
			_ = dropInput(fd, shown)
		}
	}()

	// A terminal that edits lines gives one line to a read, so nothing is read past it.
	line, _, err := readLine(ctx, in, nil)
	if err != nil {
		return nil, err
	}

	if len(line) >= lineLimit {
		return nil, errTooLong
	}

	answered = true

	return erase(line), nil
}

// waitInput waits until a file has input or has ended. It does not wait for a closed file, whose read
// says what is wrong.
//
// It waits with select, the one call macOS documents for terminals as well as for pipes and files.
//
// Parameters:
//   - ctx: ends the wait.
//   - fd: the file's descriptor.
//
// Returns:
//   - error: ctx's end, or the failure to wait.
func waitInput(ctx context.Context, fd int) error {
	if fd < 0 {
		return nil
	}

	ended, end, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("wait for input: %w", err)
	}

	defer func() { _, _ = ended.Close(), end.Close() }()

	// Closing one end of the pipe makes the other ready, which ends the wait.
	stop := context.AfterFunc(ctx, func() { _ = end.Close() })
	defer stop()

	endedFD := int(ended.Fd())
	if max(fd, endedFD) >= unix.FD_SETSIZE {
		return errTooManyFiles
	}

	for {
		var ready unix.FdSet

		ready.Set(fd)
		ready.Set(endedFD)

		_, err = unix.Select(max(fd, endedFD)+1, &ready, nil, nil, nil)

		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return fmt.Errorf("wait for input: %w", err)
		case ready.IsSet(endedFD):
			return context.Cause(ctx) //nolint:wrapcheck // The cause says why the wait ended.
		default:
			return nil
		}
	}
}
