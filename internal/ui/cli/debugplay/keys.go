// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debugplay

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// key is a player control decoded from terminal input.
type key int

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

// parseKeys decodes the controls in one read of raw terminal input. Unknown bytes are ignored.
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

// byteKey maps a single input byte to a control.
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
