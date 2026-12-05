// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	radioflags "github.com/nicholas-fedor/gofi/internal/cli/flags/radio"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/session"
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
		importCommand(rootFlags),
		listCommand(rootFlags),
		playCommand(rootFlags),
		removeCommand(rootFlags),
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
	var addFlags radioflags.AddFlags

	cmd := &cobra.Command{
		Use:   "add NAME URL | --from-browser ID [NAME]",
		Short: "Add a station by its stream URL, or one radio-browser.info lists",
		Long: "Add a station by its name and stream URL. Or pick one radio-browser.info lists with " +
			"--from-browser and either the ID gofi radio search shows or the station's full ID. A station " +
			"picked from radio-browser keeps its genre, country, codec, bitrate, homepage and logo. It keeps " +
			"its name too, unless NAME gives another. Each play of it tells radio-browser the station was started. " +
			"The logo shows in the cover's place while the station's stream names no art.",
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
			if addFlags.FromBrowser == "" {
				return addStation(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], args[1], &addFlags)
			}

			finder, err := newFinder(rootFlags)
			if err != nil {
				return err
			}

			name := ""
			if len(args) > 0 {
				name = args[0]
			}

			return addPicked(cmd.Context(), cmd.OutOrStdout(), finder, rootFlags.DataDir, name, &addFlags)
		},
	}

	addFlags.Bind(cmd.Flags())

	return cmd
}

// searchCommand returns radio search.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func searchCommand(rootFlags *root.Flags) *cobra.Command {
	var searchFlags radioflags.SearchFlags

	cmd := &cobra.Command{
		Use:   "search [QUERY...]",
		Short: "Find stations in radio-browser.info",
		Long: "Find working stations in radio-browser.info, the community station directory, by a part of " +
			"their name and the filters given. The table shows each station's name, codec, bitrate, country, " +
			"first tags and an ID that gofi radio add --from-browser takes. With no query and no filter, it " +
			"lists the stations with the most votes. With --order clicks it lists those started most in the last day.",
		Example: `  gofi radio search groove salad
  gofi radio search --tag jazz --country FR --order clicks
  gofi radio search --codec FLAC --limit 50
  gofi radio search`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			finder, err := newFinder(rootFlags)
			if err != nil {
				return err
			}

			return searchStations(cmd.Context(), cmd.OutOrStdout(), finder, strings.Join(args, " "), &searchFlags)
		},
	}

	searchFlags.Bind(cmd.Flags())

	return cmd
}

// browseCommand returns radio browse.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func browseCommand(rootFlags *root.Flags) *cobra.Command {
	var browseFlags radioflags.BrowseFlags

	cmd := &cobra.Command{
		Use:   "browse tags|countries|languages",
		Short: "List the tags, countries or languages of radio-browser.info's stations",
		Long: "List the tags, the countries or the languages of radio-browser.info's working stations. " +
			"Each shows how many stations have it, most first. Pass one to gofi radio search with --tag, " +
			"--country or --language.",
		Example: `  gofi radio browse tags --limit 30
  gofi radio browse countries`,
		ValidArgs: []string{listTags, listCountries, listLanguages},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			finder, err := newFinder(rootFlags)
			if err != nil {
				return err
			}

			return browseList(cmd.Context(), cmd.OutOrStdout(), finder.Client, args[0], browseFlags.Limit)
		},
	}

	browseFlags.Bind(cmd.Flags())

	return cmd
}

// importCommand returns radio import.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func importCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "import PLAYLIST",
		Short: "Add every station of an M3U or PLS playlist",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return importStations(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0])
		},
	}
}

// listCommand returns radio list.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func listCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the stations",
		Args:  cobra.NoArgs,
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return listStations(cmd.Context(), cmd.OutOrStdout(), sess)
		}),
	}
}

// playCommand returns radio play.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func playCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "play NAME...",
		Short: "Play a station in the running gofi",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.Join(args, " ")

			play := func(ctx context.Context, client *ipc.Client) error {
				return playStation(ctx, remote.Remote{Client: client}, name)
			}

			return session.Running(cmd.Context(), rootFlags.DataDir, play)
		},
	}
}

// removeCommand returns radio remove.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func removeCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME...",
		Short: "Remove a station",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return removeStation(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "))
		},
	}
}
