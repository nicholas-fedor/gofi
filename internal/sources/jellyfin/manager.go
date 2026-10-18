// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// Manager adds, signs in to again and edits the Jellyfin servers of the running gofi, through
// the manager of its sources, by Quick Connect or a password. A password goes no further than
// the login, and only the access token is kept.
type Manager struct {
	// accounts finds, names, stores and registers the servers.
	accounts *accounts.Manager
}

// Name names Jellyfin servers: on the first run's button and in the add source menu, and as the
// name of a server added.
const Name = "Jellyfin"

// NewManager returns the manager of the Jellyfin servers.
//
// Parameters:
//   - accts: the manager of the running gofi's sources.
//
// Returns:
//   - *Manager: the manager.
func NewManager(accts *accounts.Manager) *Manager {
	return &Manager{accounts: accts}
}

// AddJellyfin waits for the user to approve the Quick Connect code, then adds the server as
// Jellyfin, or with the first number from two that no source has, and registers its playback
// source. A cancel stops the wait but not the add that follows the approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - qc: the sign-in.
//
// Returns:
//   - accounts.Connection: the new server's connection.
//   - error: the wait's failure or end, or the add's failure.
func (m *Manager) AddJellyfin(ctx context.Context, qc *QuickConnect) (accounts.Connection, error) {
	login, err := qc.Wait(ctx, accounts.SignInPoll)
	if err != nil {
		return accounts.Connection{}, err
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	return m.enlist(ctx, &login)
}

// AddJellyfinPassword logs in to a Jellyfin server with a password and adds it. The password
// goes no further than the login.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - accounts.Connection: the new server's connection.
//   - error: the secrets store or login failure, or the add's failure.
func (m *Manager) AddJellyfinPassword(
	ctx context.Context, rawURL, user string, password secrets.Secret,
) (accounts.Connection, error) {
	login, err := m.logIn(ctx, rawURL, user, password)
	if err != nil {
		return accounts.Connection{}, err
	}

	return m.enlist(ctx, &login)
}

// RelinkJellyfin waits for the user to approve the Quick Connect code, then stores the new
// token for the server with key and builds its server again.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the server's key.
//   - qc: the sign-in.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: the wait's failure or end, or the relink's failure.
func (m *Manager) RelinkJellyfin(ctx context.Context, key string, qc *QuickConnect) (accounts.Connection, error) {
	login, err := qc.Wait(ctx, accounts.SignInPoll)
	if err != nil {
		return accounts.Connection{}, err
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	return m.accounts.Relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return Relink(ctx, m.accounts.DB(), creds, acct, &login)
	})
}

// RelinkJellyfinPassword logs in to a Jellyfin server with a password and stores the new token
// for the server with key.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: the secrets store or login failure, or the relink's failure.
func (m *Manager) RelinkJellyfinPassword(
	ctx context.Context, key, rawURL, user string, password secrets.Secret,
) (accounts.Connection, error) {
	login, err := m.logIn(ctx, rawURL, user, password)
	if err != nil {
		return accounts.Connection{}, err
	}

	return m.accounts.Relink(ctx, key, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return Relink(ctx, m.accounts.DB(), creds, acct, &login)
	})
}

// StartJellyfin starts a Quick Connect sign-in to a Jellyfin server as a new device, once the
// secrets store is open, so the user approves nothing that cannot be kept.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//
// Returns:
//   - *QuickConnect: the sign-in, with its code.
//   - error: the secrets store failure, [ErrQuickConnectOff], or the call failure.
func (m *Manager) StartJellyfin(ctx context.Context, rawURL string) (*QuickConnect, error) {
	_, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return nil, err
	}

	deviceID, err := accounts.NewDeviceID()
	if err != nil {
		return nil, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return StartQuickConnect(ctx, rawURL, deviceID, m.accounts.Client())
}

// enlist adds a Jellyfin server the user signed in to and registers its playback source.
//
// Parameters:
//   - ctx: bounds the writes.
//   - login: the login.
//
// Returns:
//   - accounts.Connection: the new server's connection.
//   - error: the secrets store or database failure.
func (m *Manager) enlist(ctx context.Context, login *Login) (accounts.Connection, error) {
	creds, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return accounts.Connection{}, err
	}

	name, err := m.accounts.FreeName(ctx, Name)
	if err != nil {
		return accounts.Connection{}, err
	}

	added, err := Add(ctx, m.accounts.DB(), creds, name, login)
	if err != nil {
		return accounts.Connection{}, err
	}

	return m.accounts.Enlist(ctx, creds, &added), nil
}

// logIn logs in to a Jellyfin server with a password as a new device, once the secrets store is
// open.
//
// Parameters:
//   - ctx: bounds the calls.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - Login: the login.
//   - error: the secrets store failure, or the login failure.
func (m *Manager) logIn(ctx context.Context, rawURL, user string, password secrets.Secret) (Login, error) {
	_, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return Login{}, err
	}

	deviceID, err := accounts.NewDeviceID()
	if err != nil {
		return Login{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return LogIn(ctx, rawURL, deviceID, user, password, m.accounts.Client())
}
