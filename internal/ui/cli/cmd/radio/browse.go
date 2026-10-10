// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/app/metadata"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/radiocli"
)

// searchCommand returns radio search.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func searchCommand(rootFlags *root.Flags) *cobra.Command {
	var searchFlags radio.SearchFlags

	cmd := &cobra.Command{
		Use:   "search [QUERY...]",
		Short: "Find stations in radio-browser.info",
		Long: "Find working stations in radio-browser.info, the community station directory, by a part of " +
			"their name and the filters given. The table shows each station's name, codec, bitrate, country, " +
			"first tags and an ID that gofi radio add --from-browser takes. With no query and no filter, it " +
			"lists the stations with the most votes, or with --order clicks those started most in the last day.",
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

			return finder.Search(cmd.Context(), cmd.OutOrStdout(), &radiocli.SearchRequest{
				Query: strings.Join(args, " "), Tag: searchFlags.Tag, Country: searchFlags.Country,
				Language: searchFlags.Language, Codec: searchFlags.Codec, Order: searchFlags.Order,
				Limit: searchFlags.Limit,
			})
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
	var browseFlags radio.BrowseFlags

	cmd := &cobra.Command{
		Use:   "browse tags|countries|languages",
		Short: "List the tags, countries or languages of radio-browser.info's stations",
		Long: "List the tags, the countries or the languages of radio-browser.info's working stations, " +
			"with how many stations each has, most first. Pass one to gofi radio search with --tag, " +
			"--country or --language.",
		Example: `  gofi radio browse tags --limit 30
  gofi radio browse countries`,
		ValidArgs: []string{radiocli.ListTags, radiocli.ListCountries, radiocli.ListLanguages},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			finder, err := newFinder(rootFlags)
			if err != nil {
				return err
			}

			return finder.Browse(cmd.Context(), cmd.OutOrStdout(), args[0], browseFlags.Limit)
		},
	}

	browseFlags.Bind(cmd.Flags())

	return cmd
}

// addPicked runs radio add --from-browser.
//
// Parameters:
//   - cmd: the command.
//   - rootFlags: the root flags.
//   - addFlags: the add flags, with the station's ID.
//   - args: the name the user gave, if any.
//
// Returns:
//   - error: the add failure.
func addPicked(cmd *cobra.Command, rootFlags *root.Flags, addFlags *radio.AddFlags, args []string) error {
	finder, err := newFinder(rootFlags)
	if err != nil {
		return err
	}

	pick := &radiocli.Pick{ID: addFlags.FromBrowser, Name: "", Genre: addFlags.Genre, Country: addFlags.Country}
	if len(args) > 0 {
		pick.Name = args[0]
	}

	err = finder.Add(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, pick)
	if err != nil {
		return err //nolint:wrapcheck // The add's errors say what failed.
	}

	return nil
}

// newFinder returns what finds stations in radio-browser.info for the commands: the directory's
// client, which names gofi's version, and the file of the last search in the cache directory.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - radiocli.Finder: the finder.
//   - error: the directories cannot be resolved.
func newFinder(rootFlags *root.Flags) (radiocli.Finder, error) {
	resolved, err := dirs.Resolve(rootFlags.DataDir)
	if err != nil {
		return radiocli.Finder{}, fmt.Errorf("radio: %w", err)
	}

	return radiocli.Finder{
		Directory: browser.NewDefault(metadata.GetInfo().Version), Memory: resolved.RadioSearch(),
	}, nil
}
