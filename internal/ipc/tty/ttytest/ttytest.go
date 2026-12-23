// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ttytest

import (
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Bounds of the helpers.
const (
	// tries is how many pseudo-terminals Open opens before it gives up.
	tries = 5
	// showTimeout is how long Shows waits.
	showTimeout = 10 * time.Second
)

// Open returns a new pseudo-terminal, closed when the test ends. It skips the test on a system
// without pseudo-terminals, such as Windows.
//
// Under load, creack/pty v1.1.24 can return the controlling side of one pseudo-terminal with the
// terminal side of another, which may be the user's own. The same bug can make the open fail, such
// as when it opens another pseudo-terminal that is still locked. When an open fails or its sides do
// not belong together, Open opens another pair, up to 5 pairs.
//
// Parameters:
//   - tb: the test, failed when no pair belongs together.
//
// Returns:
//   - side: the terminal side, which a program reads and writes.
//   - control: the controlling side, on which the test types and reads what is drawn.
//
//nolint:nonamedreturns // Same-type returns need names.
func Open(tb testing.TB) (side, control *os.File) {
	tb.Helper()

	var openErr error

	for range tries {
		opened, peer, err := pty.Open()

		switch {
		case errors.Is(err, pty.ErrUnsupported):
			tb.Skip("this system has no pseudo-terminals")
		case err != nil:
			openErr = err
		case paired(tb, opened, peer):
			tb.Cleanup(func() {
				_ = peer.Close()
				_ = opened.Close()
			})

			return peer, opened
		default:
			_ = peer.Close()
			_ = opened.Close()
		}
	}

	tb.Fatalf("no pseudo-terminal whose two sides belong together in %d tries (last open error: %v)",
		tries, openErr)

	return nil, nil
}

// Shows checks that want is the next text on a terminal. It fails after 10 seconds without it, so an empty
// terminal cannot hang the test.
//
// Parameters:
//   - tb: the test.
//   - control: the controlling side of the terminal.
//   - want: the text.
func Shows(tb testing.TB, control io.Reader, want string) {
	tb.Helper()

	got := make(chan string, 1)

	// The read ends once the bytes arrive, or with a failure once the test closes the terminal.
	go func() {
		shown, _ := io.ReadAll(io.LimitReader(control, int64(len(want)))) //nolint:errcheck // The text says enough.

		got <- string(shown)
	}()

	select {
	case shown := <-got:
		assert.Equal(tb, want, shown)
	case <-time.After(showTimeout):
		require.Failf(tb, "the terminal does not show enough", "want %q", want)
	}
}
