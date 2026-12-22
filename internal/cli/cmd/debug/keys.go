// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"golang.org/x/term"
)

// key is a player control decoded from terminal input.
type key int

// keyboard is the terminal in raw mode, read for the player's controls until it is closed.
type keyboard struct {
	// tty is the terminal.
	tty *os.File
	// saved is the terminal's state before raw mode, which close restores.
	saved *term.State
	// stop stops the key reader.
	stop context.CancelFunc
	// readers tracks the key reader.
	readers sync.WaitGroup
}

// Player controls.
const (
	keyToggle key = iota + 1
	keyNext
	keyPrev
	keySeekBack
	keySeekForward
	keyVolumeUp
	keyVolumeDown
	keyRepeat
	keyShuffle
	keyQuit
)

const (
	// ctrlC is the byte a raw-mode terminal sends for Ctrl-C.
	ctrlC = 0x03
	// escape starts an arrow key sequence (ESC [ A..D).
	escape = 0x1b
	// pollInterval is how often the key reader checks for cancellation.
	pollInterval = 100 * time.Millisecond
	// readSize is the most input read at once. Keys arrive a few bytes at a time.
	readSize = 32
)

// openKeyboard puts the terminal in raw mode and starts sending the controls read from it on keys.
//
// Parameters:
//   - ctx: stops the key reader when it ends.
//   - keys: receives the controls.
//
// Returns:
//   - *keyboard: the keyboard, whose close restores the terminal.
//   - error: a failure to open the terminal, to set its read deadlines, or to put it in raw mode.
func openKeyboard(ctx context.Context, keys chan<- key) (*keyboard, error) {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return nil, fmt.Errorf("terminal: %w", err)
	}

	// Read deadlines let the key reader stop on cancellation.
	err = tty.SetReadDeadline(time.Time{})
	if err != nil {
		_ = tty.Close()

		return nil, fmt.Errorf("terminal: %w", err)
	}

	saved, err := withFD(tty, term.MakeRaw)
	if err != nil {
		_ = tty.Close()

		return nil, err
	}

	readerCtx, stop := context.WithCancel(ctx)
	board := &keyboard{tty: tty, saved: saved, stop: stop, readers: sync.WaitGroup{}}

	board.readers.Go(func() {
		//nolint:errcheck // A failed tty only disables the keys.
		_ = readKeys(readerCtx, tty, keys)
	})

	return board, nil
}

// close stops reading keys and restores the terminal.
func (b *keyboard) close() {
	b.stop()
	b.readers.Wait()

	//nolint:errcheck // Restoring the terminal is best effort while playback ends.
	_, _ = withFD(b.tty, func(fd int) (*term.State, error) {
		return nil, term.Restore(fd, b.saved)
	})
	_ = b.tty.Close()
}

// parseKeys decodes the controls in one read of raw terminal input, ignoring unknown bytes.
//
// Parameters:
//   - input: the bytes read.
//
// Returns:
//   - []key: the controls, in the order pressed.
func parseKeys(input []byte) []key {
	var keys []key

	for i := 0; i < len(input); i++ {
		if input[i] == escape {
			if i+2 < len(input) && input[i+1] == '[' {
				if k, ok := arrowKey(input[i+2]); ok {
					keys = append(keys, k)
				}

				i += 2
			}

			continue
		}

		if k, ok := byteKey(input[i]); ok {
			keys = append(keys, k)
		}
	}

	return keys
}

// byteKey maps an input byte to a control.
//
// Parameters:
//   - b: the byte.
//
// Returns:
//   - key: the control.
//   - bool: false for a byte that is no control.
func byteKey(b byte) (key, bool) {
	switch b {
	case ' ':
		return keyToggle, true
	case 'n':
		return keyNext, true
	case 'b':
		return keyPrev, true
	case '+', '=':
		return keyVolumeUp, true
	case '-':
		return keyVolumeDown, true
	case 'r':
		return keyRepeat, true
	case 's':
		return keyShuffle, true
	case 'q', ctrlC:
		return keyQuit, true
	default:
		return 0, false
	}
}

// arrowKey maps the final byte of an arrow key sequence to a control.
//
// Parameters:
//   - b: the byte.
//
// Returns:
//   - key: the control.
//   - bool: false for a sequence that is not an arrow key.
func arrowKey(b byte) (key, bool) {
	switch b {
	case 'A':
		return keyVolumeUp, true
	case 'B':
		return keyVolumeDown, true
	case 'C':
		return keySeekForward, true
	case 'D':
		return keySeekBack, true
	default:
		return 0, false
	}
}

// readKeys sends decoded controls from tty until ctx is canceled or the read fails. tty must
// support read deadlines so that the reader can notice cancellation.
//
// Parameters:
//   - ctx: ends the reads, which is noticed within one read deadline.
//   - tty: the terminal, in raw mode.
//   - out: where each control is sent.
//
// Returns:
//   - error: the read failure, or nil once ctx is canceled.
func readKeys(ctx context.Context, tty *os.File, out chan<- key) error {
	var buf [readSize]byte

	for ctx.Err() == nil {
		err := tty.SetReadDeadline(time.Now().Add(pollInterval))
		if err != nil {
			return fmt.Errorf("read keys: %w", err)
		}

		n, err := tty.Read(buf[:])
		for _, k := range parseKeys(buf[:n]) {
			select {
			case out <- k:
			case <-ctx.Done():
				return nil
			}
		}

		if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
			return fmt.Errorf("read keys: %w", err)
		}
	}

	return nil
}

// withFD runs apply with the descriptor of f. Unlike File.Fd, it leaves the descriptor in
// non-blocking mode, which read deadlines depend on.
//
// Parameters:
//   - f: the terminal's file.
//   - apply: the call to make with the descriptor.
//
// Returns:
//   - *term.State: the terminal state apply returned.
//   - error: the failure to get the descriptor, or the failure of apply.
func withFD(f *os.File, apply func(fd int) (*term.State, error)) (*term.State, error) {
	conn, err := f.SyscallConn()
	if err != nil {
		return nil, fmt.Errorf("terminal: %w", err)
	}

	var (
		state    *term.State
		applyErr error
	)

	err = conn.Control(func(fd uintptr) {
		state, applyErr = apply(int(fd))
	})
	if err != nil {
		return nil, fmt.Errorf("terminal: %w", err)
	}

	if applyErr != nil {
		return nil, fmt.Errorf("terminal: %w", applyErr)
	}

	return state, nil
}
