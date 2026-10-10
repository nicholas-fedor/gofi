// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/scrobblecli"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/sourcecli"
)

// NewCommand returns the scrobble command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scrobble",
		Short: "Link ListenBrainz and Last.fm, and see what plays wait for them",
		Args:  cobra.NoArgs,
	}

	listenBrainz := &cobra.Command{
		Use:   "listenbrainz",
		Short: "Link ListenBrainz",
		Args:  cobra.NoArgs,
	}

	listenBrainz.AddCommand(&cobra.Command{
		Use:   "login",
		Short: "Link ListenBrainz with the user token from listenbrainz.org/settings",
		Args:  cobra.NoArgs,
		RunE: withSession(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return scrobblecli.LoginListenBrainz(cmd.Context(), cmd.OutOrStdout(), sess, options(cmd, sess))
		}),
	})

	lastfm := &cobra.Command{
		Use:   "lastfm",
		Short: "Link Last.fm",
		Args:  cobra.NoArgs,
	}

	lastfm.AddCommand(&cobra.Command{
		Use:   "login",
		Short: "Link Last.fm with your own API account from last.fm/api/account/create",
		Args:  cobra.NoArgs,
		RunE: withSession(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return scrobblecli.LoginLastfm(cmd.Context(), cmd.OutOrStdout(), sess, options(cmd, sess))
		}),
	})

	cmd.AddCommand(
		listenBrainz,
		lastfm,
		&cobra.Command{
			Use:       "logout listenbrainz|lastfm",
			Short:     "Unlink a service and drop the plays waiting for it",
			Args:      cobra.ExactArgs(1),
			ValidArgs: []string{scrobble.ListenBrainz, scrobble.Lastfm},
			RunE: withSession(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
				return scrobblecli.Logout(cmd.Context(), cmd.OutOrStdout(), sess, args[0], options(cmd, sess))
			}),
		},
		&cobra.Command{
			Use:   "status",
			Short: "Show which services are linked and how many plays wait for each",
			Args:  cobra.NoArgs,
			RunE: reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
				return scrobblecli.Status(cmd.Context(), cmd.OutOrStdout(), sess)
			}),
		},
	)

	return cmd
}

// options returns what the scrobble commands reach the secrets store, the terminal and the
// services through.
//
// Parameters:
//   - cmd: the command, whose standard error takes the questions.
//   - sess: the session with the secrets settings.
//
// Returns:
//   - *scrobblecli.Options: the options.
func options(cmd *cobra.Command, sess *session.Session) *scrobblecli.Options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())

	return &scrobblecli.Options{
		Secrets: sourcecli.OpenSecrets(sess, ask), Ask: ask, HTTP: httpx.NewClient(),
		Endpoints: scrobble.DefaultEndpoints(),
	}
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
			return fmt.Errorf("scrobble: %w", err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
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
			return fmt.Errorf("scrobble: %w", err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}
