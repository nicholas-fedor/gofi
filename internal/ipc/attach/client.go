// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package attach

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// leaveTimeout is how long gofi serve has to let go of the terminal. It takes up to [tty.LeaveTime] to
// stop the TUI, and the rest is for the connection to close.
const leaveTimeout = tty.LeaveTime + time.Second

// Attach hands the running gofi this terminal over client, and gofi runs the TUI on it.
//
// It waits until the TUI closes, handing it each size resized delivers. The caller keeps the
// terminal as it is meanwhile and reads nothing from it.
//
// Parameters:
//   - ctx: cancellation, which closes the TUI. Attach waits up to 3 seconds for that.
//   - client: the greeted client of the running gofi, which serves nothing else meanwhile.
//   - in: the terminal's input.
//   - out: the terminal's output.
//   - env: this gofi's environment, which tells what the terminal can draw.
//   - size: the terminal's size.
//   - resized: delivers the terminal's size each time it changes.
//
// Returns:
//   - error: nil once the TUI closes, [tty.ErrReplaced] when another terminal took it over, a
//     failure when the TUI did not close in time, the server's refusal, or the connection failure.
func Attach(
	ctx context.Context, client *ipc.Client, in, out *os.File, env []string, size tty.Size,
	resized <-chan tty.Size,
) error {
	params := attachParams{Env: env, Size: size}

	//nolint:wrapcheck // TakeOver says what failed, and callers check the refusal and tty.ErrReplaced.
	return client.TakeOver(ctx, params, leaveTimeout, func(
		conn *net.UnixConn, lines *bufio.Scanner, note func(method string, params any) error,
	) error {
		err := sendTerminal(conn, in, out)
		if err != nil {
			return err
		}

		done := make(chan struct{})

		var wg sync.WaitGroup

		defer wg.Wait()
		defer close(done)

		wg.Go(func() { sendResizes(note, resized, done) })

		return waitDetach(lines)
	})
}

// sendResizes sends each size resized delivers to the server until done closes.
//
// Parameters:
//   - note: sends the server a notification.
//   - resized: delivers the terminal's size each time it changes.
//   - done: closes once the attach ends.
func sendResizes(note func(method string, params any) error, resized <-chan tty.Size, done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case size := <-resized:
			err := note(methodResize, size)
			if err != nil {
				return
			}
		}
	}
}

// waitDetach reads the server's notifications until it closes the connection.
//
// Parameters:
//   - lines: the scanner reading the connection.
//
// Returns:
//   - error: nil once the server closes, or [tty.ErrReplaced] when another terminal took the TUI
//     over.
func waitDetach(lines *bufio.Scanner) error {
	replaced := false

	for lines.Scan() {
		var note struct {
			Method string `json:"method"`
		}

		if json.Unmarshal(lines.Bytes(), &note) == nil && note.Method == methodReplaced {
			replaced = true
		}
	}

	if replaced {
		return tty.ErrReplaced
	}

	return nil
}
