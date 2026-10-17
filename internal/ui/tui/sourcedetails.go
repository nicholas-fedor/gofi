// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// sourceDetails is what the cards show beyond the source list.
type sourceDetails struct {
	// servers holds each server's address and user, by key.
	servers map[string]serverDetails
	// logins holds how each YouTube source signs in, by key.
	logins map[string]youtube.Login
	// googles holds the keys of the YouTube sources that keep a Google sign-in, used or not.
	googles map[string]bool
	// backend is the secrets.backend setting, keyring or file, or "" while it is not known.
	backend string
	// folders are the music folders.
	folders []string
}

// serverDetails is the address and user of one server's account.
type serverDetails struct {
	// url is the server address.
	url string
	// user is the account name on the server, or "" for an account that logs in with a key.
	user string
}

// readDetails reads what the cards show beyond the source list: the music folders, where
// credentials are kept, the address and user of every server, and how every YouTube source signs
// in, by key.
//
// Parameters:
//   - ctx: bounds the reads.
//   - admin: reads the details.
//
// Returns:
//   - sourceDetails: the details.
//   - error: the first failed read.
func readDetails(ctx context.Context, admin SourceAdmin) (sourceDetails, error) {
	folders, err := admin.Folders(ctx)
	if err != nil {
		return sourceDetails{}, fmt.Errorf("read music folders: %w", err)
	}

	backend, err := admin.Backend(ctx)
	if err != nil {
		return sourceDetails{}, fmt.Errorf("read secrets backend: %w", err)
	}

	all, err := admin.Accounts(ctx)
	if err != nil {
		return sourceDetails{}, fmt.Errorf("list sources: %w", err)
	}

	servers := make(map[string]serverDetails, len(all))
	for i := range all {
		servers[remote.Key(&all[i])] = serverDetails{url: all[i].URL, user: all[i].User}
	}

	return sourceDetails{
		servers: servers, logins: readLogins(all), googles: keptGoogles(all), backend: backend, folders: folders,
	}, nil
}
