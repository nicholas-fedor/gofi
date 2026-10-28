// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	sourceflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// searchArgs is how many arguments source search takes: the name, and on or off.
const searchArgs = 2

// NewCommand returns the source command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//   - connector: builds the music servers source test logs in to.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags, connector accounts.Connector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "source",
		Short: "Add, edit, list, test and remove music servers, YouTube and SoundCloud, and choose what search asks",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(
		addCommand(rootFlags, connector), editCommand(rootFlags, connector), listCommand(rootFlags),
		testCommand(rootFlags, connector), removeCommand(rootFlags, connector), searchCommand(rootFlags),
	)

	return cmd
}

// editCommand returns source edit.
//
// Parameters:
//   - rootFlags: the root flags.
//   - connector: the kinds the edit signs in with.
//
// Returns:
//   - *cobra.Command: the command.
func editCommand(rootFlags *root.Flags, connector accounts.Connector) *cobra.Command {
	var editFlags sourceflags.EditFlags

	cmd := &cobra.Command{
		Use:   "edit NAME",
		Short: "Rename a source, or change its address or how it signs in",
		Long: "Rename a source, or change its address or how it signs in. The source keeps its songs in the " +
			"queue and in playlists. Nothing is stored unless the server accepts the new details.\n\n" +
			"A Subsonic server takes --url, --user and --password, which asks for the password on the terminal " +
			"and keeps only a new salted token. Without --password, its stored token logs in at the new address. " +
			"A Jellyfin server keeps its token for a new --url, and signs in again with --password or " +
			"--quick-connect, which a new --user needs. A Plex server takes --name alone, and signs in again " +
			"from gofi's Sources view.\n\n" +
			"A YouTube source reads a browser's cookies, a Google account, or both. --cookies-from-browser and " +
			"--google turn a way on, --no-cookies and --no-google turn it off, and a way no flag names stays " +
			"as it is. --no-account turns both off. A Google account turned off keeps its client and refresh " +
			"token in the secrets store, and --google turns it on again with them, without signing in. " +
			"--google on a source that uses its Google account, or keeps none, signs in again. " +
			"--forget-google turns it off and deletes its client and refresh token.\n\n" +
			"A SoundCloud source signs in again with --sign-in, with the app it keeps, as gofi source add " +
			"soundcloud signs in.",
		Example: "  gofi source edit home --name den\n" +
			"  gofi source edit den --url https://music.example.com --password\n" +
			"  gofi source edit YouTube --cookies-from-browser zen\n" +
			"  gofi source edit YouTube --cookies-from-browser brave:\"Profile 1\" --google\n" +
			"  gofi source edit YouTube --no-google\n" +
			"  gofi source edit YouTube --forget-google\n" +
			"  gofi source edit YouTube --no-account\n" +
			"  gofi source edit SoundCloud --sign-in",
		Args: cobra.ExactArgs(1),
		RunE: owner.Locking(rootFlags, ErrEditWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				change := edit{
					Name: editFlags.Name, URL: editFlags.URL, User: editFlags.User, Cookies: editFlags.Cookies,
					Password: editFlags.Password, QuickConnect: editFlags.QuickConnect,
					Google: editFlags.Google, NoGoogle: editFlags.NoGoogle, NoCookies: editFlags.NoCookies,
					NoAccount: editFlags.NoAccount, ForgetGoogle: editFlags.ForgetGoogle, SignIn: editFlags.SignIn,
				}

				return editSource(cmd.Context(), cmd.OutOrStdout(), sess, args[0], &change,
					newOptions(cmd, sess, connector))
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
		Short: "List the music servers",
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
//   - connector: builds the music servers it logs in to.
//
// Returns:
//   - *cobra.Command: the command.
func testCommand(rootFlags *root.Flags, connector accounts.Connector) *cobra.Command {
	return &cobra.Command{
		Use:   "test NAME",
		Short: "Log in to a source with its stored credentials",
		Long: "Log in to a source with its stored credentials. It runs beside a running gofi, apart from a " +
			"SoundCloud source, whose test renews its sign-in and so needs gofi to be quit first.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return testSource(cmd, rootFlags, args[0], func(sess *session.Session) *options {
				return newOptions(cmd, sess, connector)
			})
		},
	}
}

// removeCommand returns source remove.
//
// Parameters:
//   - rootFlags: the root flags.
//   - connector: the kinds, which the options carry.
//
// Returns:
//   - *cobra.Command: the command.
func removeCommand(rootFlags *root.Flags, connector accounts.Connector) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME",
		Short: "Remove a music server, its credentials and its songs in the queue",
		Args:  cobra.ExactArgs(1),
		RunE: owner.Locking(rootFlags, ErrRemoveWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				return removeSource(cmd.Context(), cmd.OutOrStdout(), sess, args[0], newOptions(cmd, sess, connector))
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
		Short:   "Put a music server, or local for the music folders, in search or leave it out",
		Example: "  gofi source search plex off\n  gofi source search local on",
		Args:    cobra.ExactArgs(searchArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			return setSearch(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], args[1])
		},
	}
}
