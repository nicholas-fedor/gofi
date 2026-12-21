// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Player is the running gofi as the commands control it: its playback, its queue, and the state it
// streams.
//
//nolint:interfacebloat // The whole control surface every command takes, met by the running gofi.
type Player interface {
	playback.Transport
	remote.Editor
	// Status returns the playback state.
	Status(ctx context.Context) (remote.Status, error)
	// Queue returns the whole queue in play order.
	Queue(ctx context.Context) (remote.QueuePage, error)
	// Follow streams the playback state to a function until the context is canceled or the
	// connection ends.
	Follow(ctx context.Context, fn func(st *remote.Status) error) error
	// Play replaces the queue with files and folders and plays them from the first file.
	Play(ctx context.Context, paths []string) error
	// PlayLinks replaces the queue with what links name and plays it.
	PlayLinks(ctx context.Context, links []string) error
	// Add appends files to the queue.
	Add(ctx context.Context, paths []string) error
	// Remove deletes a queue entry.
	Remove(ctx context.Context, id uint64) error
	// Jump plays a queue entry.
	Jump(ctx context.Context, id uint64) error
	// SetSleep sets the sleep timer, or turns it off with the zero timer.
	SetSleep(ctx context.Context, timer sleep.Timer) error
	// Quit stops gofi serve.
	Quit(ctx context.Context) error
}

// The running gofi's playback over the socket is the player.
var _ Player = remote.Remote{Client: nil}

// withPlayer connects to the running gofi for the length of one command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory selects the instance.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withPlayer(
	rootFlags *root.Flags, run func(cmd *cobra.Command, args []string, player Player) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		return session.Running(cmd.Context(), rootFlags.DataDir, func(_ context.Context, client *ipc.Client) error {
			return run(cmd, args, remote.Remote{Client: client})
		})
	}
}

// withArg adapts a command implementation that takes one argument.
//
// Parameters:
//   - rootFlags: the root flags.
//   - run: the implementation.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withArg(
	rootFlags *root.Flags, run func(ctx context.Context, player Player, arg string) error,
) func(*cobra.Command, []string) error {
	return withPlayer(rootFlags, func(cmd *cobra.Command, args []string, player Player) error {
		return run(cmd.Context(), player, args[0])
	})
}

// withArgs adapts a command implementation that takes every argument.
//
// Parameters:
//   - rootFlags: the root flags.
//   - run: the implementation.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withArgs(
	rootFlags *root.Flags, run func(ctx context.Context, player Player, args []string) error,
) func(*cobra.Command, []string) error {
	return withPlayer(rootFlags, func(cmd *cobra.Command, args []string, player Player) error {
		return run(cmd.Context(), player, args)
	})
}

// wrap adds what was being done to a call failure. A failure the server reports already says what
// failed, so it is returned as it is.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure, or nil.
//
// Returns:
//   - error: the failure, or nil.
func wrap(action string, err error) error {
	var rpcErr *ipc.Error

	if err == nil || errors.As(err, &rpcErr) {
		return err
	}

	return fmt.Errorf("%s: %w", action, err)
}
