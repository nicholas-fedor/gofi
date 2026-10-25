// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// Manager signs in to plex.tv for the running gofi, adds the servers of the approved account,
// signs a Plex source in again and renames one, through the manager of its sources.
type Manager struct {
	// accounts finds, names, stores and registers the servers.
	accounts *accounts.Manager
	// tv is plex.tv's address, which the sign-ins go through.
	tv string
}

// Name names Plex servers: on the first run's button and in the add source menu, and as the
// name of a server added.
const Name = "Plex"

// ErrServerGone is returned when the server of a Plex source is no longer on the account the
// user signed in with.
var ErrServerGone = errors.New("the Plex server is not on this account")

// NewManager returns the manager of the Plex servers.
//
// Parameters:
//   - accts: the manager of the running gofi's sources.
//   - tv: plex.tv's address, such as [DefaultTV].
//
// Returns:
//   - *Manager: the manager.
func NewManager(accts *accounts.Manager, tv string) *Manager {
	return &Manager{accounts: accts, tv: tv}
}

// AddPlex adds a server of the approved account as Plex, or with the first number from two that
// no source has, and registers its playback source.
//
// Parameters:
//   - ctx: bounds the calls.
//   - link: the approved sign-in.
//   - server: the server.
//
// Returns:
//   - accounts.Connection: the new server's connection.
//   - error: the secrets store failure, [ErrUnreachable], or the add's failure.
func (m *Manager) AddPlex(ctx context.Context, link *Link, server *Resource) (accounts.Connection, error) {
	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return accounts.Connection{}, err
	}

	name, err := m.accounts.FreeName(ctx, Name)
	if err != nil {
		return accounts.Connection{}, err
	}

	added, err := link.Add(ctx, m.accounts.DB(), creds, name, server)
	if err != nil {
		return accounts.Connection{}, err
	}

	return m.accounts.Enlist(ctx, creds, &added), nil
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
//   - accounts.Connection: the server's new connection.
//   - error: [ErrServerGone], [ErrUnreachable], or the relink's failure.
func (m *Manager) RelinkPlex(ctx context.Context, key string, link *Link) (accounts.Connection, error) {
	servers, err := link.Servers(ctx)
	if err != nil {
		return accounts.Connection{}, err
	}

	return m.accounts.Relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		for i := range servers {
			if servers[i].ClientIdentifier == acct.Extra[ExtraMachine] {
				return link.Relink(ctx, m.accounts.DB(), creds, acct, &servers[i])
			}
		}

		return accounts.Account{}, ErrServerGone
	})
}

// RenameSource gives the Plex source with key a new name and builds its server again, as
// [accounts.Manager.RenameSource] does. A Plex source's address and sign-in come from plex.tv,
// so its name is all its edit changes.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: a name [accounts.CheckRename] refuses, or the rename's failure.
func (m *Manager) RenameSource(ctx context.Context, key, name string) (accounts.Connection, error) {
	return m.accounts.RenameSource(ctx, key, name)
}

// StartPlex starts a plex.tv sign-in as a new client, once the secrets store is open, so the
// user approves nothing that cannot be kept.
//
// Parameters:
//   - ctx: bounds the calls.
//
// Returns:
//   - *Link: the sign-in, with its code.
//   - error: the secrets store failure, or the call failure.
func (m *Manager) StartPlex(ctx context.Context) (*Link, error) {
	_, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return nil, err
	}

	clientID, err := accounts.NewDeviceID()
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return StartLink(ctx, m.accounts.Client(), m.tv, clientID)
}

// WaitPlex waits for the user to approve the plex.tv code, then lists the servers to offer:
// the ones the account owns, or every one when it owns none.
//
// Parameters:
//   - ctx: bounds the wait.
//   - link: the sign-in.
//
// Returns:
//   - []Resource: the servers to offer.
//   - error: [ErrLinkExpired], the wait's end, or the call failure.
func (*Manager) WaitPlex(ctx context.Context, link *Link) ([]Resource, error) {
	err := link.Wait(ctx, accounts.SignInPoll)
	if err != nil {
		return nil, err
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	servers, err := link.Servers(ctx)
	if err != nil {
		return nil, err
	}

	return Choices(servers), nil
}
