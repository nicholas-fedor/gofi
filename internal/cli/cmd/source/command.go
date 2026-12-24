// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// searchArgs is how many arguments source search takes, which are the name and on or off.
const searchArgs = 2

// NewCommand returns the source command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory selects the session.
//   - kinds: the kinds the commands sign in with, by kind, such as [accounts.KindSubsonic].
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags, kinds map[string]accounts.Kind) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "source",
		Short: "Manage music servers, YouTube, and SoundCloud",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(
		addCommand(rootFlags, kinds), editCommand(rootFlags, kinds), listCommand(rootFlags),
		testCommand(rootFlags, kinds), removeCommand(rootFlags, kinds), searchCommand(rootFlags),
	)

	return cmd
}

// editCommand returns source edit.
//
// Parameters:
//   - rootFlags: the root flags.
//   - kinds: the kinds the edit signs in with, by kind.
//
// Returns:
//   - *cobra.Command: the command.
func editCommand(rootFlags *root.Flags, kinds map[string]accounts.Kind) *cobra.Command {
	var editFlags sourceflags.EditFlags

	cmd := &cobra.Command{
		Use:   "edit NAME",
		Short: "Rename a source or change its address or sign-in",
		Long: "Rename a source or change its address or sign-in. Its songs stay in the queue and in playlists. " +
			"gofi saves nothing unless the server accepts the change.\n\n" +
			"Quit gofi first. A Plex server takes --name alone.",
		Example: "  gofi source edit home --name den\n" +
			"  gofi source edit den --url https://music.example.com --password\n" +
			"  gofi source edit YouTube --cookies-from-browser zen\n" +
			"  gofi source edit YouTube --cookies-from-browser brave:\"Profile 1\" --google\n" +
			"  gofi source edit YouTube --no-google\n" +
			"  gofi source edit YouTube --forget-google\n" +
			"  gofi source edit YouTube --no-account\n" +
			"  gofi source edit YouTube --sign-in\n" +
			"  gofi source edit SoundCloud --sign-in",
		Args: cobra.ExactArgs(1),
		RunE: owner.Locking(rootFlags, errEditWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				change := edit{
					Name: editFlags.Name, URL: editFlags.URL, User: editFlags.User, Cookies: editFlags.Cookies,
					Password: editFlags.Password, QuickConnect: editFlags.QuickConnect,
					Google: editFlags.Google, NoGoogle: editFlags.NoGoogle, NoCookies: editFlags.NoCookies,
					NoAccount: editFlags.NoAccount, ForgetGoogle: editFlags.ForgetGoogle, SignIn: editFlags.SignIn,
				}

				return editSource(cmd.Context(), cmd.OutOrStdout(), sess, args[0], &change,
					newOptions(cmd, sess, kinds))
			},
		),
	}

	editFlags.Bind(cmd.Flags())
	cmd.MarkFlagsMutuallyExclusive(sourceflags.CookiesFlag, sourceflags.NoCookiesFlag)
	cmd.MarkFlagsMutuallyExclusive(sourceflags.GoogleFlag, sourceflags.NoGoogleFlag)
	cmd.MarkFlagsMutuallyExclusive(sourceflags.GoogleFlag, sourceflags.ForgetGoogleFlag)

	for _, way := range []string{
		sourceflags.CookiesFlag, sourceflags.NoCookiesFlag, sourceflags.GoogleFlag, sourceflags.NoGoogleFlag,
	} {
		cmd.MarkFlagsMutuallyExclusive(sourceflags.NoAccountFlag, way)
	}

	cmd.MarkFlagsMutuallyExclusive(sourceflags.PasswordFlag, sourceflags.QuickConnectFlag)

	return cmd
}

// listCommand returns source list.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func listCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the sources you added",
		Args:  cobra.NoArgs,
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return listSources(cmd.Context(), cmd.OutOrStdout(), sess)
		}),
	}
}

// testCommand returns source test.
//
// Parameters:
//   - rootFlags: the root flags.
//   - kinds: the kinds that build the sources it logs in to, by kind.
//
// Returns:
//   - *cobra.Command: the command.
func testCommand(rootFlags *root.Flags, kinds map[string]accounts.Kind) *cobra.Command {
	return &cobra.Command{
		Use:   "test NAME",
		Short: "Sign in to a source with its stored credentials",
		Long:  "Sign in to a source with its stored credentials. Quit gofi before you test SoundCloud.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return testSource(cmd, rootFlags, args[0], func(sess *session.Session) *options {
				return newOptions(cmd, sess, kinds)
			})
		},
	}
}

// removeCommand returns source remove.
//
// Parameters:
//   - rootFlags: the root flags.
//   - kinds: the kinds, by kind, which go into the options.
//
// Returns:
//   - *cobra.Command: the command.
func removeCommand(rootFlags *root.Flags, kinds map[string]accounts.Kind) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "Remove a source, its credentials, and its songs in the queue",
		Args:  cobra.ExactArgs(1),
		RunE: owner.Locking(rootFlags, errRemoveWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				return removeSource(cmd.Context(), cmd.OutOrStdout(), sess, args[0], newOptions(cmd, sess, kinds))
			},
		),
	}
}

// searchCommand returns source search.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func searchCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:     "search NAME on|off",
		Short:   "Include or exclude a source from search",
		Example: "  gofi source search plex off\n  gofi source search local on",
		Args:    cobra.ExactArgs(searchArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			return setSearch(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], args[1])
		},
	}
}
