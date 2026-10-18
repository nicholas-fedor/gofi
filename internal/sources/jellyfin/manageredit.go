// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// EditJellyfin records a new name and address for a Jellyfin server, once its stored token works
// at the address, as [Update] checks it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - rawURL: the new address, or the current one.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: a name [accounts.CheckRename] refuses, the update's failure, or the rename's.
func (m *Manager) EditJellyfin(ctx context.Context, key, name, rawURL string) (accounts.Connection, error) {
	return m.accounts.EditServer(ctx, key, name,
		func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
			edit := Edit{Login: nil, URL: rawURL}

			return Update(ctx, m.accounts.DB(), creds, acct, &edit, m.accounts.Client())
		})
}

// EditJellyfinPassword logs in to a Jellyfin server with a password as the device its tokens are
// tied to, then records the new name and the new token. The password goes no further than the
// login.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - rawURL: the server address.
//   - user: the account name.
//   - password: the account's password.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: a name [accounts.CheckRename] refuses, the login failure, or the update's failure.
func (m *Manager) EditJellyfinPassword(
	ctx context.Context, key, name, rawURL, user string, password secrets.Secret,
) (accounts.Connection, error) {
	return m.accounts.EditServer(ctx, key, name,
		func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
			device, err := Device(acct)
			if err != nil {
				return accounts.Account{}, err
			}

			login, err := LogIn(ctx, rawURL, device, user, password, m.accounts.Client())
			if err != nil {
				return accounts.Account{}, err
			}

			return Update(ctx, m.accounts.DB(), creds, acct, &Edit{Login: &login, URL: ""}, m.accounts.Client())
		})
}

// EditJellyfinQuick waits for the user to approve the Quick Connect code, then records the new
// name and the new token. A cancel stops the wait but not the edit that follows the approval.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - qc: the sign-in.
//
// Returns:
//   - accounts.Connection: the server's new connection.
//   - error: the wait's failure or end, a name [accounts.CheckRename] refuses, or the update's
//     failure.
func (m *Manager) EditJellyfinQuick(
	ctx context.Context, key, name string, qc *QuickConnect,
) (accounts.Connection, error) {
	login, err := qc.Wait(ctx, accounts.SignInPoll)
	if err != nil {
		return accounts.Connection{}, err
	}

	ctx, cancel := accounts.Finishing(ctx)
	defer cancel()

	return m.accounts.EditServer(ctx, key, name,
		func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
			return Update(ctx, m.accounts.DB(), creds, acct, &Edit{Login: &login, URL: ""}, m.accounts.Client())
		})
}

// StartJellyfinEdit starts a Quick Connect sign-in to a Jellyfin server as the device its tokens
// are tied to, once the secrets store is open.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - rawURL: the server address.
//
// Returns:
//   - *QuickConnect: the sign-in, with its code.
//   - error: the secrets store failure, [accounts.ErrNoAccount], or the start's failure.
func (m *Manager) StartJellyfinEdit(ctx context.Context, key, rawURL string) (*QuickConnect, error) {
	_, err := m.accounts.OpenSecrets(ctx)
	if err != nil {
		return nil, err
	}

	acct, err := m.accounts.ByKey(ctx, key)
	if err != nil {
		return nil, err
	}

	device, err := Device(&acct)
	if err != nil {
		return nil, err
	}

	return StartQuickConnect(ctx, rawURL, device, m.accounts.Client())
}
