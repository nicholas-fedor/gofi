// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
)

// details is what the cards show beyond the source list.
type details struct {
	// servers holds each server's address and user, by key.
	servers map[string]Server
	// logins holds how each YouTube source signs in, by key.
	logins map[string]youtubekind.Login
	// googles holds the keys of the YouTube sources that keep a Google sign-in, used or not.
	googles map[string]bool
	// backend is the secrets.backend setting, keyring or file, or "" while it is not known.
	backend string
	// folders are the music folders.
	folders []string
}

// Server is the address, user and sign-in method of one server's account, as its card shows them
// and its sign-in and edit dialogs start from.
type Server struct {
	// URL is the server address.
	URL string
	// User is the account name on the server, or "" for an account that logs in with a key.
	User string
	// Method is the method the account signs in with, as its kind names it, for a kind whose
	// accounts record one, such as subsonic. It is "" for the other kinds.
	Method string
}

// readDetails reads what the cards show beyond the source list. It reads the music folders and
// where credentials are kept. It reads the address, user and sign-in method of every server and
// how every YouTube source signs in, by key.
//
// Parameters:
//   - ctx: bounds the reads.
//   - deps: the music folders, the credentials' backend and the accounts, which hold the
//     details.
//
// Returns:
//   - details: the details.
//   - error: the first failed read.
func readDetails(ctx context.Context, deps *Deps) (details, error) {
	folders, err := deps.Folders.Folders(ctx)
	if err != nil {
		return details{}, fmt.Errorf("read music folders: %w", err)
	}

	backend, err := deps.Backend.Backend(ctx)
	if err != nil {
		return details{}, fmt.Errorf("read secrets backend: %w", err)
	}

	all, err := deps.Accounts.Accounts(ctx)
	if err != nil {
		return details{}, fmt.Errorf("list sources: %w", err)
	}

	servers := make(map[string]Server, len(all))
	for i := range all {
		server := Server{URL: all[i].URL, User: all[i].User, Method: ""}
		if all[i].Kind == accounts.KindSubsonic {
			server.Method = subsonickind.MethodOf(&all[i])
		}

		servers[all[i].Key()] = server
	}

	return details{
		servers: servers, logins: readLogins(all), googles: keptGoogles(all), backend: backend, folders: folders,
	}, nil
}
