// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Change records a kind's part of a change to an account, such as a new address or a new
// sign-in, and returns the account as stored.
//
// Parameters:
//   - creds: the secrets store, or nil for a source that keeps no credentials.
//   - acct: the account.
//
// Returns:
//   - Account: the account as stored.
//   - error: the failure to record the change.
type Change func(creds secrets.Store, acct *Account) (Account, error)

// Edit checks a new name before anything changes, records the kind's part of an edit through
// update, and renames the account when the name changed, as gofi source edit does.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - creds: the secrets store, or nil for a source that keeps no credentials.
//   - update: records the kind's part of the edit.
//
// Returns:
//   - Account: the account as stored.
//   - error: [ErrNoAccount], a name [CheckRename] refuses, or the failure of update or of the
//     rename.
func (m *Manager) Edit(ctx context.Context, key, name string, creds secrets.Store, update Change) (Account, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return Account{}, err
	}

	renamed := name != acct.Name
	if renamed {
		err = CheckRename(ctx, m.db, &acct, name)
		if err != nil {
			return Account{}, err
		}
	}

	edited, err := update(creds, &acct)
	if err != nil {
		return Account{}, err
	}

	if !renamed {
		return edited, nil
	}

	return Rename(ctx, m.db, &edited, name)
}

// EditServer edits a server: it checks the new name before anything changes, records the
// kind's part through update, renames the server when the name changed, then builds its server
// again and registers its playback source in place of the old one.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name, or the current one.
//   - update: records the kind's part of the edit.
//
// Returns:
//   - Connection: the server's new connection.
//   - error: the secrets store failure, [ErrNoAccount], a name [CheckRename] refuses, or the
//     failure of update or of the rename.
func (m *Manager) EditServer(ctx context.Context, key, name string, update Change) (Connection, error) {
	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return Connection{}, err
	}

	edited, err := m.Edit(ctx, key, name, creds, update)
	if err != nil {
		return Connection{}, err
	}

	return m.Enlist(ctx, creds, &edited), nil
}

// Relink stores new credentials for the server with key through update, then builds its server
// again and registers its playback source in place of the old one.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - update: stores the credentials for the account, and returns it as stored.
//
// Returns:
//   - Connection: the server's new connection.
//   - error: the secrets store failure, [ErrNoAccount], or the failure of update.
func (m *Manager) Relink(ctx context.Context, key string, update Change) (Connection, error) {
	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return Connection{}, err
	}

	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return Connection{}, err
	}

	relinked, err := update(creds, &acct)
	if err != nil {
		return Connection{}, err
	}

	return m.Enlist(ctx, creds, &relinked), nil
}

// Rename gives the source with key a new name, once the name is free. Its credentials and its
// playback source stay as they are, so a source that spends its refresh tokens goes on.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - Account: the account as stored.
//   - error: [ErrNoAccount], a name [CheckRename] refuses, or the rename's failure.
func (m *Manager) Rename(ctx context.Context, key, name string) (Account, error) {
	return m.Edit(ctx, key, name, nil, keep)
}

// RenameSource gives a server a new name and builds its server again, as the Plex edit does.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name.
//
// Returns:
//   - Connection: the server's new connection.
//   - error: a name [CheckRename] refuses, or the rename's failure.
func (m *Manager) RenameSource(ctx context.Context, key, name string) (Connection, error) {
	return m.EditServer(ctx, key, name, keep)
}

// keep records nothing, for an edit that only renames the account.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - Account: the account as it is.
//   - error: nil.
func keep(_ secrets.Store, acct *Account) (Account, error) {
	return *acct, nil
}
