// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/status"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
)

// moveArgs is how many arguments queue move takes: the entry ID and the offset.
const moveArgs = 2

// NewCommands returns the commands that control the running gofi.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the instance.
//
// Returns:
//   - []*cobra.Command: the commands.
func NewCommands(rootFlags *root.Flags) []*cobra.Command {
	commands := []*cobra.Command{
		{
			Use:     "play [PATH...|LINK...]",
			Short:   "Play files and folders, or YouTube links, replacing the queue, or resume with neither",
			Example: "  gofi play ~/Music/Mezzanine\n  gofi play https://youtu.be/dQw4w9WgXcQ",
			RunE:    withArgs(rootFlags, remotecli.Play),
		},
		transport(rootFlags, "pause", "Pause playback", remotecli.Remote.Pause),
		transport(rootFlags, "resume", "Resume playback", remotecli.Remote.Resume),
		transport(rootFlags, "toggle", "Pause or resume playback", remotecli.Remote.Toggle),
		transport(rootFlags, "stop", "Stop playback and keep the queue", remotecli.Remote.Stop),
		transport(rootFlags, "next", "Skip to the next track", remotecli.Remote.Next),
		transport(rootFlags, "prev", "Restart the track or go back one", remotecli.Remote.Prev),
		{
			Use:   "seek POSITION",
			Short: "Seek to a position such as 1:30, or by an offset such as +10s",
			Example: "  gofi seek 1:30\n  gofi seek +10s\n" +
				"  gofi seek -- -15s    # -- keeps a negative offset from reading as a flag",
			Args: cobra.ExactArgs(1),
			RunE: withArg(rootFlags, remotecli.Seek),
		},
		{
			Use:   "volume LEVEL",
			Short: "Set the volume in percent, or change it by an offset such as +5",
			Example: "  gofi volume 70\n  gofi volume +5\n" +
				"  gofi volume -- -10    # -- keeps -10 from reading as a flag",
			Args: cobra.ExactArgs(1),
			RunE: withArg(rootFlags, remotecli.Volume),
		},
		{
			Use:       "repeat off|all|one",
			Short:     "Set the repeat mode",
			Args:      cobra.ExactArgs(1),
			ValidArgs: []string{"off", "all", "one"},
			RunE:      withArg(rootFlags, remotecli.Repeat),
		},
		{
			Use:       "shuffle [on|off]",
			Short:     "Turn shuffle on or off, or flip it",
			Args:      cobra.MaximumNArgs(1),
			ValidArgs: []string{"on", "off"},
			RunE:      withArgs(rootFlags, remotecli.Shuffle),
		},
		statusCommand(rootFlags),
		queueCommand(rootFlags),
	}

	return commands
}

// queueCommand returns the queue command, which lists the queue and has subcommands to change
// it.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func queueCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "queue",
		Short: "List the queue",
		Args:  cobra.NoArgs,
		RunE: withRemote(rootFlags, func(cmd *cobra.Command, _ []string, remote remotecli.Remote) error {
			return remotecli.Queue(cmd.Context(), remote, cmd.OutOrStdout())
		}),
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "add PATH...",
			Short: "Add files and folders to the end of the queue",
			Args:  cobra.MinimumNArgs(1),
			RunE:  withArgs(rootFlags, remotecli.Add),
		},
		&cobra.Command{
			Use:   "remove ID",
			Short: "Remove a queue entry by the ID gofi queue lists",
			Args:  cobra.ExactArgs(1),
			RunE:  withArg(rootFlags, remotecli.Remove),
		},
		&cobra.Command{
			Use:   "jump ID",
			Short: "Play a queue entry by the ID gofi queue lists",
			Args:  cobra.ExactArgs(1),
			RunE:  withArg(rootFlags, remotecli.Jump),
		},
		&cobra.Command{
			Use:   "move ID OFFSET",
			Short: "Move a queue entry down by OFFSET places, or up when OFFSET is negative",
			Example: "  gofi queue move 12 2\n" +
				"  gofi queue move 12 -- -1    # -- keeps -1 from reading as a flag",
			Args: cobra.ExactArgs(moveArgs),
			RunE: withRemote(rootFlags, func(cmd *cobra.Command, args []string, remote remotecli.Remote) error {
				return remotecli.Move(cmd.Context(), remote, args[0], args[1])
			}),
		},
		transport(rootFlags, "clear", "Remove every queue entry except the current one", remotecli.Remote.Clear),
		transport(rootFlags, "reshuffle", "Shuffle the queue entries up next once", remotecli.Remote.Reshuffle),
	)

	return cmd
}

// statusCommand returns the status command.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func statusCommand(rootFlags *root.Flags) *cobra.Command {
	var flags status.Flags

	show := withRemote(rootFlags, func(cmd *cobra.Command, _ []string, remote remotecli.Remote) error {
		if flags.JSON {
			return remotecli.StatusJSON(cmd.Context(), remote, cmd.OutOrStdout())
		}

		return remotecli.Status(cmd.Context(), remote, cmd.OutOrStdout())
	})

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show what is playing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, data, out := cmd.Context(), rootFlags.DataDir, cmd.OutOrStdout()

			switch {
			case flags.Follow && flags.JSON:
				return remotecli.FollowJSON(ctx, data, remotecli.RetryInterval, out)
			case flags.Follow:
				return remotecli.FollowText(ctx, data, remotecli.RetryInterval, out)
			default:
				return show(cmd, args)
			}
		},
	}

	flags.Bind(cmd.Flags())

	return cmd
}

// transport returns a command without arguments that makes one call.
//
// Parameters:
//   - rootFlags: the root flags.
//   - use: the command name.
//   - short: the help text.
//   - call: the call to make, as a method expression such as remotecli.Remote.Pause.
//
// Returns:
//   - *cobra.Command: the command.
func transport(
	rootFlags *root.Flags, use, short string, call func(remotecli.Remote, context.Context) error,
) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: withRemote(rootFlags, func(cmd *cobra.Command, _ []string, remote remotecli.Remote) error {
			return call(remote, cmd.Context())
		}),
	}
}

// withArg adapts an action that takes one argument.
//
// Parameters:
//   - rootFlags: the root flags.
//   - action: the action.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withArg(
	rootFlags *root.Flags, action func(ctx context.Context, remote remotecli.Remote, arg string) error,
) func(*cobra.Command, []string) error {
	return withRemote(rootFlags, func(cmd *cobra.Command, args []string, remote remotecli.Remote) error {
		return action(cmd.Context(), remote, args[0])
	})
}

// withArgs adapts an action that takes every argument.
//
// Parameters:
//   - rootFlags: the root flags.
//   - action: the action.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withArgs(
	rootFlags *root.Flags, action func(ctx context.Context, remote remotecli.Remote, args []string) error,
) func(*cobra.Command, []string) error {
	return withRemote(rootFlags, func(cmd *cobra.Command, args []string, remote remotecli.Remote) error {
		return action(cmd.Context(), remote, args)
	})
}

// withRemote connects to the running gofi for the length of one command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the instance.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withRemote(
	rootFlags *root.Flags, run func(cmd *cobra.Command, args []string, remote remotecli.Remote) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		return remotecli.Run(cmd.Context(), rootFlags.DataDir, func(_ context.Context, remote remotecli.Remote) error {
			return run(cmd, args, remote)
		})
	}
}
