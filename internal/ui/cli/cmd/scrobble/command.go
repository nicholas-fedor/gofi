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

	for _, service := range scrobble.Builtin(scrobble.DefaultEndpoints()) {
		cmd.AddCommand(serviceCommand(rootFlags, service))
	}

	cmd.AddCommand(logoutCommand(rootFlags), statusCommand(rootFlags))

	return cmd
}

// serviceCommand returns scrobble <service>, such as scrobble listenbrainz, with its login.
//
// Parameters:
//   - rootFlags: the root flags.
//   - service: the service.
//
// Returns:
//   - *cobra.Command: the command.
func serviceCommand(rootFlags *root.Flags, service scrobble.Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   service.Name(),
		Short: "Link " + service.Label(),
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(loginCommand(rootFlags, service))

	return cmd
}

// loginCommand returns scrobble <service> login, which holds the instance lock while it links
// the service.
//
// Parameters:
//   - rootFlags: the root flags.
//   - service: the service.
//
// Returns:
//   - *cobra.Command: the command.
func loginCommand(rootFlags *root.Flags, service scrobble.Service) *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: loginShort(service),
		Args:  cobra.NoArgs,
		RunE: owner.Locking(rootFlags, nil, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			opts := newOptions(cmd, sess)

			linked, err := opts.services.Named(service.Name())
			if err != nil {
				return err //nolint:wrapcheck // The services name the ones there are.
			}

			return login(cmd.Context(), cmd.OutOrStdout(), sess, linked, opts)
		}),
	}
}

// loginShort returns the help of a service's login, which says where its credentials come from.
//
// Parameters:
//   - service: the service.
//
// Returns:
//   - string: the help.
func loginShort(service scrobble.Service) string {
	switch service.Name() {
	case scrobble.ListenBrainz:
		return "Link ListenBrainz with the user token from listenbrainz.org/settings"
	case scrobble.Lastfm:
		return "Link Last.fm with your own API account from last.fm/api/account/create"
	default:
		return "Link " + service.Label()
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
