// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// AddPlex adds a server of the approved account as Plex, or with the first number from two that
// no source has, and registers its playback source.
//
// Parameters:
//   - ctx: bounds the calls.
//   - link: the approved sign-in.
//   - server: the server.
//
// Returns:
//   - remote.Connection: the new server's connection.
//   - error: the secrets store failure, [plex.ErrUnreachable], or the add's failure.
func (a *accountAdmin) AddPlex(
	ctx context.Context, link *remote.PlexLink, server *plex.Resource,
) (remote.Connection, error) {
	creds, err := a.creds.get(ctx)
	if err != nil {
		return remote.Connection{}, err
	}

	name, err := a.freeName(ctx, plexSourceName)
	if err != nil {
		return remote.Connection{}, err
	}

	added, err := link.Add(ctx, a.db, creds, name, server)
	if err != nil {
		return remote.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	return remote.Enlist(ctx, creds, &added, a.registry, a.http), nil
}

// RelinkPlex stores the approved account's new tokens for the Plex source with key, reaching
// the same server it was added with.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - link: the approved sign-in.
//
// Returns:
//   - remote.Connection: the server's new connection.
//   - error: errPlexServerGone, [plex.ErrUnreachable], or the relink's failure.
func (a *accountAdmin) RelinkPlex(ctx context.Context, key string, link *remote.PlexLink) (remote.Connection, error) {
	servers, err := link.Servers(ctx)
	if err != nil {
		return remote.Connection{}, err //nolint:wrapcheck // The dialog names the server.
	}

	return a.relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		for i := range servers {
			if servers[i].ClientIdentifier == acct.Extra[remote.ExtraPlexMachine] {
				return link.Relink(ctx, a.db, creds, acct, &servers[i])
			}
		}

		return accounts.Account{}, errPlexServerGone
	})
}

// StartPlex starts a plex.tv sign-in as a new client, once the secrets store is open, so the
// user approves nothing that cannot be kept.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *remote.PlexLink: the sign-in, with its code.
//   - error: the secrets store failure, or the call failure.
func (a *accountAdmin) StartPlex(ctx context.Context) (*remote.PlexLink, error) {
	_, err := a.creds.get(ctx)
	if err != nil {
		return nil, err
	}

	clientID, err := accounts.NewDeviceID()
	if err != nil {
		return nil, err //nolint:wrapcheck // remote errors already say what failed.
	}

	return remote.StartPlexLink(ctx, a.http, a.plexTV, clientID) //nolint:wrapcheck // Named by the dialog.
}

// WaitPlex waits for the user to approve the plex.tv code, then lists the servers to offer:
// the ones the account owns, or every one when it owns none.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//
// Returns:
//   - []plex.Resource: the servers to offer.
//   - error: [remote.ErrLinkExpired], the wait's end, or the call failure.
func (a *accountAdmin) WaitPlex(ctx context.Context, link *remote.PlexLink) ([]plex.Resource, error) {
	err := link.Wait(ctx, signInPoll)
	if err != nil {
		return nil, err //nolint:wrapcheck // The dialog names the server.
	}

	ctx, cancel := finishing(ctx)
	defer cancel()

	servers, err := link.Servers(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The dialog names the server.
	}

	return remote.PlexChoices(servers), nil
}
