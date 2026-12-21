// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// showStatus writes one line per service with its name, the account it is linked to, whether its
// setting is on, and how many plays wait for it. It reads only the database, so it never asks for
// the secrets file's passphrase, and shows no credential.
//
// Parameters:
//   - ctx: bounds the reads.
//   - out: where the status goes.
//   - sess: the session.
//   - services: the scrobbling services.
//
// Returns:
//   - error: the read or write failure.
func showStatus(ctx context.Context, out io.Writer, sess *session.Session, services scrobble.Services) error {
	statuses, err := scrobble.Statuses(ctx, sess.Store, services)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	table := output.NewTable(out)

	for _, status := range statuses {
		on, readErr := settings.Get(ctx, sess.Settings, status.Setting)
		if readErr != nil {
			return fmt.Errorf("read scrobble setting: %w", readErr)
		}

		table.Row(status.Service, account(&status), map[bool]string{true: "on", false: "off"}[on],
			strconv.Itoa(status.Queued)+" queued")
	}

	return table.Flush()
}

// account describes what a service is linked to.
//
// Parameters:
//   - status: the service's status.
//
// Returns:
//   - string: linked as the account, a request to sign in again as the account when the service
//     refused the sign-in, not linked, or each server's own sign-in for the servers.
func account(status *scrobble.Status) string {
	switch {
	case status.Service == scrobble.Servers:
		return "each server's own sign-in"
	case status.Refused:
		return "sign in again as " + status.User
	case status.Linked:
		return "linked as " + status.User
	default:
		return "not linked"
	}
}
