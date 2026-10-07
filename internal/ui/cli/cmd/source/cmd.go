// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/sourcecli"
)

// addArgs is how many arguments source add subsonic takes: the name and the URL.
const addArgs = 2

// NewCommand returns the source command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "source",
		Short: "Add, list, test and remove music servers",
		Args:  cobra.NoArgs,
	}

	add := &cobra.Command{
		Use:   "add",
		Short: "Add a music server",
		Args:  cobra.NoArgs,
	}

	add.AddCommand(addSubsonicCommand(rootFlags), addJellyfinCommand(rootFlags), addPlexCommand(rootFlags))

	cmd.AddCommand(
		add,
		&cobra.Command{
			Use:   "list",
			Short: "List the music servers",
			Args:  cobra.NoArgs,
			RunE: withSession(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
				return sourcecli.List(cmd.Context(), cmd.OutOrStdout(), sess)
			}),
		},
		&cobra.Command{
			Use:   "test NAME",
			Short: "Log in to a music server with its stored credentials",
			Args:  cobra.ExactArgs(1),
			RunE: withSession(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
				return sourcecli.Test(cmd.Context(), cmd.OutOrStdout(), sess, args[0], options(cmd, sess))
			}),
		},
		syncCommand(rootFlags),
		&cobra.Command{
			Use:   "remove NAME",
			Short: "Remove a music server, its credentials and its songs",
			Args:  cobra.ExactArgs(1),
			RunE: withSession(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
				return sourcecli.Remove(cmd.Context(), cmd.OutOrStdout(), sess, args[0], options(cmd, sess))
			}),
		},
	)

	return cmd
}

// addSubsonicCommand returns source add subsonic.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addSubsonicCommand(rootFlags *root.Flags) *cobra.Command {
	var addFlags source.AddFlags

	cmd := &cobra.Command{
		Use:     "subsonic NAME URL",
		Short:   "Add a Navidrome or other Subsonic-compatible server",
		Example: "  gofi source add subsonic home https://music.example.com --user nick",
		Args:    cobra.ExactArgs(addArgs),
		RunE: withSession(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			login := sourcecli.SubsonicLogin{User: addFlags.User, APIKey: addFlags.APIKey}

			return sourcecli.AddSubsonic(cmd.Context(), cmd.OutOrStdout(), sess, args[0], args[1], login,
				options(cmd, sess))
		}),
	}

	addFlags.Bind(cmd.Flags())

	return cmd
}

// addJellyfinCommand returns source add jellyfin.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addJellyfinCommand(rootFlags *root.Flags) *cobra.Command {
	var addFlags source.AddFlags

	cmd := &cobra.Command{
		Use:     "jellyfin NAME URL",
		Short:   "Add a Jellyfin server",
		Example: "  gofi source add jellyfin den https://jellyfin.example.com --user nick",
		Args:    cobra.ExactArgs(addArgs),
		RunE: withSession(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			return sourcecli.AddJellyfin(cmd.Context(), cmd.OutOrStdout(), sess, args[0], args[1], addFlags.User,
				options(cmd, sess))
		}),
	}

	addFlags.BindUser(cmd.Flags())

	return cmd
}

// addPlexCommand returns source add plex.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addPlexCommand(rootFlags *root.Flags) *cobra.Command {
	var plexFlags source.PlexFlags

	cmd := &cobra.Command{
		Use:     "plex NAME",
		Short:   "Add a Plex Media Server, approving gofi on plex.tv",
		Example: "  gofi source add plex den\n  gofi source add plex den --server \"Living Room\"",
		Args:    cobra.ExactArgs(1),
		RunE: withSession(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			login := sourcecli.PlexLogin{Server: plexFlags.Server, TV: "", Poll: 0, Wait: 0}

			return sourcecli.AddPlex(cmd.Context(), cmd.OutOrStdout(), sess, args[0], login, options(cmd, sess))
		}),
	}

	plexFlags.Bind(cmd.Flags())

	return cmd
}

// syncCommand returns source sync.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func syncCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "sync [NAME]",
		Short: "Copy the song list of one music server, or all of them, into the library",
		Args:  cobra.MaximumNArgs(1),
		RunE: withSession(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			name := ""
			if len(args) > 0 {
				name = args[0]
			}

			return sourcecli.Sync(cmd.Context(), cmd.OutOrStdout(), sess, name, options(cmd, sess))
		}),
	}
}

// options returns the outside world the source commands use: the terminal for questions, the
// credential store the settings name, and an HTTP client.
//
// Parameters:
//   - cmd: the running command, whose error stream shows questions.
//   - sess: the session.
//
// Returns:
//   - *sourcecli.Options: the options.
func options(cmd *cobra.Command, sess *session.Session) *sourcecli.Options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())

	var progress io.Writer

	if stderr, ok := cmd.ErrOrStderr().(*os.File); ok && term.IsTerminal(int(stderr.Fd())) {
		progress = stderr
	}

	return &sourcecli.Options{
		Secrets: sourcecli.OpenSecrets(sess, ask), Ask: ask, HTTP: httpx.NewClient(), Progress: progress,
	}
}

// withSession opens the session for the length of one command.
//
// Parameters:
//   - rootFlags: the root flags.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withSession(
	rootFlags *root.Flags, run func(cmd *cobra.Command, args []string, sess *session.Session) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.Open(cmd.Context(), rootFlags.DataDir)
		if err != nil {
			return fmt.Errorf("source: %w", err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}
