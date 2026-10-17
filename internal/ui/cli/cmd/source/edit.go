// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/sourcecli"
)

// editCommand returns source edit.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func editCommand(rootFlags *root.Flags) *cobra.Command {
	var editFlags source.EditFlags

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
		RunE: withSession(rootFlags, sourcecli.ErrEditWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				edit := sourcecli.Edit{
					Name: editFlags.Name, URL: editFlags.URL, User: editFlags.User, Cookies: editFlags.Cookies,
					Poll: 0, Wait: 0, Password: editFlags.Password, QuickConnect: editFlags.QuickConnect,
					Google: editFlags.Google, NoGoogle: editFlags.NoGoogle, NoCookies: editFlags.NoCookies,
					NoAccount: editFlags.NoAccount, ForgetGoogle: editFlags.ForgetGoogle, SignIn: editFlags.SignIn,
				}

				return sourcecli.EditSource(cmd.Context(), cmd.OutOrStdout(), sess, args[0], &edit, options(cmd, sess))
			},
		),
	}

	editFlags.Bind(cmd.Flags())
	cmd.MarkFlagsMutuallyExclusive(source.CookiesFlag, source.NoCookiesFlag)
	cmd.MarkFlagsMutuallyExclusive(source.GoogleFlag, source.NoGoogleFlag)
	cmd.MarkFlagsMutuallyExclusive(source.GoogleFlag, source.ForgetGoogleFlag)

	for _, way := range []string{source.CookiesFlag, source.NoCookiesFlag, source.GoogleFlag, source.NoGoogleFlag} {
		cmd.MarkFlagsMutuallyExclusive(source.NoAccountFlag, way)
	}

	cmd.MarkFlagsMutuallyExclusive(source.PasswordFlag, source.QuickConnectFlag)

	return cmd
}
