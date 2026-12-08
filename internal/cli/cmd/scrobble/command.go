// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// NewCommand returns the scrobble command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//   - services: the scrobbling services the commands link and list, on the API roots they call.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags, services scrobble.Services) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "scrobble",
		Short: "Link ListenBrainz and Last.fm, and see what plays wait for them",
		Args:  cobra.NoArgs,
	}

	for _, service := range services {
		cmd.AddCommand(serviceCommand(rootFlags, services, service))
	}

	cmd.AddCommand(logoutCommand(rootFlags, services), statusCommand(rootFlags, services))

	return cmd
}

// serviceCommand returns scrobble <service>, such as "scrobble listenbrainz", with its login.
//
// Parameters:
//   - rootFlags: the root flags.
//   - services: the scrobbling services.
//   - service: the service.
//
// Returns:
//   - *cobra.Command: the command.
func serviceCommand(rootFlags *root.Flags, services scrobble.Services, service scrobble.Service) *cobra.Command {
	cmd := &cobra.Command{
		Use:   service.Name(),
		Short: "Link " + service.Label(),
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(loginCommand(rootFlags, services, service))

	return cmd
}

// loginCommand returns scrobble <service> login, which holds the instance lock while it links
// the service.
//
// Parameters:
//   - rootFlags: the root flags.
//   - services: the scrobbling services.
//   - service: the service.
//
// Returns:
//   - *cobra.Command: the command.
func loginCommand(rootFlags *root.Flags, services scrobble.Services, service scrobble.Service) *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: loginShort(service),
		Args:  cobra.NoArgs,
		RunE: owner.Locking(rootFlags, nil, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return login(cmd.Context(), cmd.OutOrStdout(), sess, service, newOptions(cmd, sess, services))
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
//   - services: the scrobbling services.
//
// Returns:
//   - *cobra.Command: the command.
func logoutCommand(rootFlags *root.Flags, services scrobble.Services) *cobra.Command {
	names := services.Names()

	return &cobra.Command{
		Use:       "logout " + strings.Join(names, "|"),
		Short:     "Unlink a service and drop the plays waiting for it",
		Args:      cobra.ExactArgs(1),
		ValidArgs: names,
		RunE: owner.Locking(rootFlags, nil, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			return logout(cmd.Context(), cmd.OutOrStdout(), sess, args[0], newOptions(cmd, sess, services))
		}),
	}
}

// statusCommand returns scrobble status, which reads alongside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags.
//   - services: the scrobbling services.
//
// Returns:
//   - *cobra.Command: the command.
func statusCommand(rootFlags *root.Flags, services scrobble.Services) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show which services are linked and how many plays wait for each",
		Args:  cobra.NoArgs,
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return showStatus(cmd.Context(), cmd.OutOrStdout(), sess, services)
		}),
	}
}
