// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/radiocli"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/remotecli"
)

// addArgs is how many arguments radio add takes: the name and the URL.
const addArgs = 2

// NewCommand returns the radio command. While gofi runs, radio add, import and remove go through
// it over its socket, and its Radio view shows each change at once. Radio search and browse ask
// radio-browser.info alone, so they work the same with or without a running gofi.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "radio",
		Short: "Add, find, list, import, play and remove internet radio stations",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(
		addCommand(rootFlags),
		searchCommand(rootFlags),
		browseCommand(rootFlags),
		&cobra.Command{
			Use:   "import PLAYLIST",
			Short: "Add every station of an M3U or PLS playlist",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return radiocli.Import(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0])
			},
		},
		&cobra.Command{
			Use:   "list",
			Short: "List the stations",
			Args:  cobra.NoArgs,
			RunE: reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
				return radiocli.List(cmd.Context(), cmd.OutOrStdout(), sess)
			}),
		},
		&cobra.Command{
			Use:   "play NAME...",
			Short: "Play a station in the running gofi",
			Args:  cobra.MinimumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				name := strings.Join(args, " ")

				play := func(ctx context.Context, remote remotecli.Remote) error {
					return remotecli.PlayStation(ctx, remote, name)
				}

				return remotecli.Run(cmd.Context(), rootFlags.DataDir, play)
			},
		},
		&cobra.Command{
			Use:   "remove NAME...",
			Short: "Remove a station",
			Args:  cobra.MinimumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return radiocli.Remove(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "))
			},
		},
	)

	return cmd
}

// addCommand returns radio add.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addCommand(rootFlags *root.Flags) *cobra.Command {
	var addFlags radio.AddFlags

	cmd := &cobra.Command{
		Use:   "add NAME URL | --from-browser ID [NAME]",
		Short: "Add a station by its stream URL, or one radio-browser.info lists",
		Long: "Add a station by its name and stream URL, or pick one radio-browser.info lists with " +
			"--from-browser and the ID gofi radio search shows, or the station's full ID. A station picked " +
			"from radio-browser keeps its name, unless NAME gives another, and its genre, country, codec, " +
			"bitrate and homepage, and each play of it tells radio-browser the station was started.",
		Example: `  gofi radio add "Groove Salad" https://ice.somafm.com/groovesalad-128-mp3
  gofi radio add FIP https://icecast.radiofrance.fr/fip-midfi.mp3 --genre "Jazz / eclectic" --country FR
  gofi radio search groove salad
  gofi radio add --from-browser 960e57c5
  gofi radio add --from-browser 960e57c5 "Groove Salad"`,
		Args: func(cmd *cobra.Command, args []string) error {
			if addFlags.FromBrowser != "" {
				return cobra.MaximumNArgs(1)(cmd, args)
			}

			return cobra.ExactArgs(addArgs)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if addFlags.FromBrowser != "" {
				return addPicked(cmd, rootFlags, &addFlags, args)
			}

			details := stations.Details{
				Genre: addFlags.Genre, Country: addFlags.Country, Codec: "", Homepage: "", UUID: "", Kbps: 0,
				Variable: false,
			}

			return radiocli.Add(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], args[1], details)
		},
	}

	addFlags.Bind(cmd.Flags())

	return cmd
}

// reading opens a read-only session for the length of one command that only reads, which takes
// no instance lock, so the command works the same alongside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func reading(
	rootFlags *root.Flags, run func(cmd *cobra.Command, args []string, sess *session.Session) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.OpenReadOnly(cmd.Context(), rootFlags.DataDir)
		if err != nil {
			return fmt.Errorf("radio: %w", err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}
