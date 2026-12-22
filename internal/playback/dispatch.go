// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
)

// command is a closure run on the controller goroutine. Commands that only read state set
// readOnly so that no snapshot is published for them.
type command struct {
	fn       func(ctx context.Context) error
	reply    chan error
	readOnly bool
}

// errDeferred is returned by a command whose reply is sent later, when work it started on another
// goroutine finishes. The command loop does not reply for it.
var errDeferred = errors.New("reply deferred")

// do runs a function on the controller goroutine with the controller's own context and then
// publishes a snapshot, and returns the function's error. The caller's context bounds only the
// wait.
//
// Parameters:
//   - ctx: bounds the wait for the function to run.
//   - fn: the change to make to the state.
//
// Returns:
//   - error: the function's failure, or the controller has stopped or ctx ended.
func (c *Controller) do(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1), readOnly: false})
}

// execute runs one command and replies to it, unless its reply comes later. Then it publishes a
// snapshot for a command that changes state.
//
// Parameters:
//   - ctx: the controller's context.
//   - cmd: the command.
func (c *Controller) execute(ctx context.Context, cmd *command) {
	err := cmd.fn(ctx)
	if !errors.Is(err, errDeferred) {
		cmd.reply <- err
	}

	if !cmd.readOnly {
		c.changed()
	}
}

// send passes a command to the controller goroutine and waits for its result.
//
// Parameters:
//   - ctx: bounds the wait.
//   - cmd: the command, whose reply channel receives the result.
//
// Returns:
//   - error: the command's failure, or the controller has stopped or ctx ended.
func (c *Controller) send(ctx context.Context, cmd command) error {
	// A select with several ready cases picks one at random, so check cancellation first.
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("playback: %w", err)
	}

	select {
	case c.cmds <- cmd:
	case <-ctx.Done():
		return fmt.Errorf("playback: %w", ctx.Err())
	case <-c.done:
		return ErrClosed
	}

	select {
	case err := <-cmd.reply:
		return err
	case <-ctx.Done():
		return fmt.Errorf("playback: %w", ctx.Err())
	case <-c.done:
		return ErrClosed
	}
}

// view runs a function on the controller goroutine without publishing a snapshot.
//
// Parameters:
//   - ctx: bounds the wait for the function to run.
//   - fn: the read of the state.
//
// Returns:
//   - error: the function's failure, or the controller has stopped or ctx ended.
func (c *Controller) view(ctx context.Context, fn func(ctx context.Context) error) error {
	return c.send(ctx, command{fn: fn, reply: make(chan error, 1), readOnly: true})
}
