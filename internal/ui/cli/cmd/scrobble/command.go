// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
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

	cmd.AddCommand(
		listenBrainzCommand(rootFlags),
		lastfmCommand(rootFlags),
		logoutCommand(rootFlags),
		statusCommand(rootFlags),
	)

	return cmd
}

// listenBrainzCommand returns scrobble listenbrainz.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func listenBrainzCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "listenbrainz",
		Short: "Link ListenBrainz",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(listenBrainzLoginCommand(rootFlags))

	return cmd
}

// listenBrainzLoginCommand returns scrobble listenbrainz login, which holds the instance lock
// while it links the service.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func listenBrainzLoginCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Link ListenBrainz with the user token from listenbrainz.org/settings",
		Args:  cobra.NoArgs,
		RunE: owner.Locking(rootFlags, nil, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return loginListenBrainz(cmd.Context(), cmd.OutOrStdout(), sess, newOptions(cmd, sess))
		}),
	}
}

// lastfmCommand returns scrobble lastfm.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func lastfmCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lastfm",
		Short: "Link Last.fm",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(lastfmLoginCommand(rootFlags))

	return cmd
}

// lastfmLoginCommand returns scrobble lastfm login, which holds the instance lock while it links
// the service.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func lastfmLoginCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Link Last.fm with your own API account from last.fm/api/account/create",
		Args:  cobra.NoArgs,
		RunE: owner.Locking(rootFlags, nil, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return loginLastfm(cmd.Context(), cmd.OutOrStdout(), sess, newOptions(cmd, sess))
		}),
	}
}

// logoutCommand returns scrobble logout, which holds the instance lock while it unlinks the
// service.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func logoutCommand(rootFlags *root.Flags) *cobra.Command {
	names := scrobble.Builtin(scrobble.DefaultEndpoints()).Names()

	return &cobra.Command{
		Use:       "logout " + strings.Join(names, "|"),
		Short:     "Unlink a service and drop the plays waiting for it",
		Args:      cobra.ExactArgs(1),
		ValidArgs: names,
		RunE: owner.Locking(rootFlags, nil, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			return logout(cmd.Context(), cmd.OutOrStdout(), sess, args[0], newOptions(cmd, sess))
		}),
	}
}

// statusCommand returns scrobble status, which reads alongside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func statusCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show which services are linked and how many plays wait for each",
		Args:  cobra.NoArgs,
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return showStatus(cmd.Context(), cmd.OutOrStdout(), sess, newOptions(cmd, sess).services)
		}),
	}
}
