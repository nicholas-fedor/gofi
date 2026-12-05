// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"time"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	statusflags "github.com/nicholas-fedor/gofi/internal/cli/flags/status"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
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
	return []*cobra.Command{
		playCommand(rootFlags),
		transportCommand(rootFlags, "pause", "Pause playback", Player.Pause),
		transportCommand(rootFlags, "resume", "Resume playback", Player.Resume),
		transportCommand(rootFlags, "toggle", "Pause or resume playback", Player.Toggle),
		transportCommand(rootFlags, "stop", "Stop playback and keep the queue", Player.Stop),
		transportCommand(rootFlags, "next", "Skip to the next track", Player.Next),
		transportCommand(rootFlags, "prev", "Restart the track or go back one", Player.Prev),
		seekCommand(rootFlags),
		volumeCommand(rootFlags),
		repeatCommand(rootFlags),
		shuffleCommand(rootFlags),
		sleepCommand(rootFlags),
		statusCommand(rootFlags),
		queueCommand(rootFlags),
		transportCommand(rootFlags, "quit", "Stop gofi serve, the background service", Player.Quit),
	}
}

// playCommand returns play.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func playCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "play [PATH...|LINK...]",
		Short: "Play files and folders, or YouTube links, replacing the queue, or resume with neither",
		Long: "Play files and folders, or YouTube links, replacing the queue, or resume with neither. A folder " +
			"stands for the audio files a scan of the music folders would index in it, in name order.",
		Example: "  gofi play ~/Music/Mezzanine\n  gofi play https://youtu.be/dQw4w9WgXcQ",
		RunE:    withArgs(rootFlags, play),
	}
}

// seekCommand returns seek.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func seekCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "seek POSITION",
		Short: "Seek to a position such as 1:30, or by an offset such as +10s",
		Example: "  gofi seek 1:30\n  gofi seek +10s\n" +
			"  gofi seek -- -15s    # -- keeps a negative offset from reading as a flag",
		Args: cobra.ExactArgs(1),
		RunE: withArg(rootFlags, seek),
	}
}

// volumeCommand returns volume.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func volumeCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "volume LEVEL",
		Short: "Set the volume in percent, or change it by an offset such as +5",
		Example: "  gofi volume 70\n  gofi volume +5\n" +
			"  gofi volume -- -10    # -- keeps -10 from reading as a flag",
		Args: cobra.ExactArgs(1),
		RunE: withArg(rootFlags, setVolume),
	}
}

// repeatCommand returns repeat.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func repeatCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:       "repeat off|all|one",
		Short:     "Set the repeat mode",
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{"off", "all", "one"},
		RunE:      withArg(rootFlags, setRepeat),
	}
}

// shuffleCommand returns shuffle.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func shuffleCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:       "shuffle [on|off]",
		Short:     "Turn shuffle on or off, or flip it",
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: []string{"on", "off"},
		RunE:      withArgs(rootFlags, setShuffle),
	}
}

// sleepCommand returns sleep.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func sleepCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "sleep [DURATION|MINUTES|end|off]",
		Short: "Pause playback after a while or at the end of the track, or show when",
		Long: "Pause playback after a while or at the end of the track, or show when. A duration such as 30m or " +
			"a number of minutes pauses once that time has passed. end stops at the end of the track that " +
			"plays, with the queue kept at the next entry. off turns the timer off.",
		Example:   "  gofi sleep 30m\n  gofi sleep 45\n  gofi sleep end\n  gofi sleep off",
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: []string{sleepEnd, sleepOff},
		RunE: withPlayer(rootFlags, func(cmd *cobra.Command, args []string, player Player) error {
			return setSleep(cmd.Context(), player, args, cmd.OutOrStdout(), time.Now())
		}),
	}
}

// statusCommand returns status.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func statusCommand(rootFlags *root.Flags) *cobra.Command {
	var flags statusflags.Flags

	show := withPlayer(rootFlags, func(cmd *cobra.Command, _ []string, player Player) error {
		if flags.JSON {
			return showStatusJSON(cmd.Context(), player, cmd.OutOrStdout())
		}

		return showStatus(cmd.Context(), player, cmd.OutOrStdout())
	})

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show what is playing",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, data, out := cmd.Context(), rootFlags.DataDir, cmd.OutOrStdout()

			switch {
			case flags.Follow && flags.JSON:
				return followJSON(ctx, data, remote.RetryInterval, out)
			case flags.Follow:
				return followText(ctx, data, remote.RetryInterval, out)
			default:
				return show(cmd, args)
			}
		},
	}

	flags.Bind(cmd.Flags())

	return cmd
}

// queueCommand returns queue, which lists the queue and has subcommands to change it.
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
		RunE: withPlayer(rootFlags, func(cmd *cobra.Command, _ []string, player Player) error {
			return listQueue(cmd.Context(), player, cmd.OutOrStdout())
		}),
	}

	cmd.AddCommand(
		queueAddCommand(rootFlags),
		queueRemoveCommand(rootFlags),
		queueJumpCommand(rootFlags),
		queueMoveCommand(rootFlags),
		transportCommand(rootFlags, "clear", "Remove every queue entry except the current one", Player.Clear),
		transportCommand(rootFlags, "reshuffle", "Shuffle the queue entries up next once", Player.Reshuffle),
	)

	return cmd
}

// queueAddCommand returns queue add.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func queueAddCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "add PATH...",
		Short: "Add files and folders to the end of the queue",
		Long: "Add files and folders to the end of the queue. A folder stands for the audio files a scan of " +
			"the music folders would index in it, in name order.",
		Args: cobra.MinimumNArgs(1),
		RunE: withArgs(rootFlags, addToQueue),
	}
}

// queueRemoveCommand returns queue remove.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func queueRemoveCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "remove ID",
		Short: "Remove a queue entry by the ID gofi queue lists",
		Args:  cobra.ExactArgs(1),
		RunE:  withArg(rootFlags, removeEntry),
	}
}

// queueJumpCommand returns queue jump.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func queueJumpCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "jump ID",
		Short: "Play a queue entry by the ID gofi queue lists",
		Args:  cobra.ExactArgs(1),
		RunE:  withArg(rootFlags, jumpToEntry),
	}
}

// queueMoveCommand returns queue move.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func queueMoveCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "move ID OFFSET",
		Short: "Move a queue entry down by OFFSET places, or up when OFFSET is negative",
		Example: "  gofi queue move 12 2\n" +
			"  gofi queue move 12 -- -1    # -- keeps -1 from reading as a flag",
		Args: cobra.ExactArgs(moveArgs),
		RunE: withPlayer(rootFlags, func(cmd *cobra.Command, args []string, player Player) error {
			return moveEntry(cmd.Context(), player, args[0], args[1])
		}),
	}
}

// transportCommand returns a command without arguments that makes one call.
//
// Parameters:
//   - rootFlags: the root flags.
//   - use: the command name.
//   - short: the help text.
//   - call: the call to make, as a method expression such as Player.Pause.
//
// Returns:
//   - *cobra.Command: the command.
func transportCommand(
	rootFlags *root.Flags, use, short string, call func(Player, context.Context) error,
) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: withPlayer(rootFlags, func(cmd *cobra.Command, _ []string, player Player) error {
			return call(player, cmd.Context())
		}),
	}
}
