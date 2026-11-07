// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
)

// errNotUnix is returned when an attach is tried over a connection that is not a Unix socket.
var errNotUnix = errors.New("attach needs a unix socket")

// Attach hands the running gofi this terminal, which then runs the TUI on it. It waits until
// the TUI closes or ctx is canceled. Each size resized delivers reaches the TUI. The caller
// keeps the terminal as it is meanwhile and reads nothing from it.
//
// Parameters:
//   - ctx: cancellation for the wait, which hangs up and so closes the TUI.
//   - in: the terminal's input.
//   - out: the terminal's output.
//   - env: this gofi's environment, which tells what the terminal can draw.
//   - size: the terminal's size.
//   - resized: delivers the terminal's size each time it changes.
//
// Returns:
//   - error: nil once the TUI closes, [tty.ErrReplaced] when another terminal took it over, the
//     server's refusal, or the connection failure.
func (c *Client) Attach(
	ctx context.Context, in, out *os.File, env []string, size tty.Size, resized <-chan tty.Size,
) error {
	unix, ok := c.conn.(*net.UnixConn)
	if !ok {
		return errNotUnix
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	stop := context.AfterFunc(ctx, func() { _ = c.conn.Close() })
	defer stop()

	err := c.conn.SetDeadline(time.Time{})
	if err != nil {
		return errors.Join(fmt.Errorf("set deadline: %w", err), context.Cause(ctx))
	}

	resp, err := c.roundTrip(methodAttach, attachParams{Env: env, Size: size}, nil)
	if err != nil {
		return ignoreCanceled(ctx, err)
	}

	if resp.Error != nil {
		return resp.Error
	}

	err = sendTerminal(unix, in, out)
	if err != nil {
		return err
	}

	done := make(chan struct{})

	var wg sync.WaitGroup

	defer wg.Wait()
	defer close(done)

	wg.Go(func() { c.sendResizes(resized, done) })

	return ignoreCanceled(ctx, c.waitDetach())
}

// sendResizes sends each size resized delivers to the server until done closes.
//
// Parameters:
//   - resized: delivers the terminal's size each time it changes.
//   - done: closes once the attach ends.
func (c *Client) sendResizes(resized <-chan tty.Size, done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case size := <-resized:
			err := c.out.Encode(sizeNote{JSONRPC: jsonrpcVersion, Method: methodResize, Params: size})
			if err != nil {
				return
			}
		}
	}
}

// waitDetach reads the server's notifications until it closes the connection.
//
// Returns:
//   - error: nil once the server closes, or [tty.ErrReplaced] when another terminal took the TUI
//     over.
func (c *Client) waitDetach() error {
	replaced := false

	for c.lines.Scan() {
		var note struct {
			Method string `json:"method"`
		}

		if json.Unmarshal(c.lines.Bytes(), &note) == nil && note.Method == methodReplaced {
			replaced = true
		}
	}

	if replaced {
		return tty.ErrReplaced
	}

	return nil
}
