// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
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

// EditWith checks a new name before anything changes, records the kind's part of an edit
// through update, and renames the account when the name changed, as gofi source edit does.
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
func (m *Manager) EditWith(
	ctx context.Context, key, name string, creds secrets.Store, update Change,
) (Account, error) {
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

// Edit edits the source with key through [Revise]: it checks a new name before anything
// changes, records the edit, renames the source when the name changed, then builds its source
// again and registers its player in place of the old one. The secrets store opens only for a
// source that keeps credentials or an edit that gives one.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - method: the sign-in method for an edit that gives a secret.
//   - in: what the edit gives.
//
// Returns:
//   - source.Connection: the source's new connection.
//   - error: the secrets store failure, [ErrNoAccount], a name [CheckRename] refuses,
//     [ErrUnknownKind], or the failure of [Revise] or of the rename.
func (m *Manager) Edit(ctx context.Context, key, name, method string, in *signin.Inputs) (source.Connection, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return source.Connection{}, err
	}

	var creds secrets.Store

	if len(acct.Fields) > 0 || in.HasSecret() {
		creds, err = m.OpenSecrets(ctx)
		if err != nil {
			return source.Connection{}, err
		}
	}

	edited, err := m.EditWith(ctx, key, name, creds, func(creds secrets.Store, acct *Account) (Account, error) {
		kind, kindErr := m.kind(acct.Kind)
		if kindErr != nil {
			return Account{}, kindErr
		}

		return Revise(ctx, m.db, creds, kind, acct, method, in, m.http)
	})
	if err != nil {
		return source.Connection{}, err
	}

	return m.Enlist(ctx, creds, &edited), nil
}

// Kept reads one credential the source with key keeps, such as the OAuth client ID an Edit
// dialog shows.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - field: the credential field.
//
// Returns:
//   - secrets.Secret: the credential.
//   - error: [ErrNoAccount], the secrets store failure, or [secrets.ErrNotFound] for a field the
//     store does not hold.
func (m *Manager) Kept(ctx context.Context, key, field string) (secrets.Secret, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return secrets.Secret{}, err
	}

	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return secrets.Secret{}, err
	}

	value, err := creds.Get(ctx, secrets.Item(acct.ID, field))
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("read %s credential %s: %w", acct.Name, field, err)
	}

	return value, nil
}

// TestEdit signs in to the source with key as [Manager.Edit] would, and stores nothing: again
// with method for an edit that gives a secret, or else with the stored credentials at the
// address and as the user the edit leaves.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - method: the sign-in method for an edit that gives a secret.
//   - in: what the edit gives.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: [ErrNoAccount], [ErrUnknownKind], [ErrBadURL], [ErrURLSecrets], the secrets store
//     failure, or the sign-in's failure.
func (m *Manager) TestEdit(ctx context.Context, key, method string, in *signin.Inputs) (signin.Result, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return signin.Result{}, err
	}

	kind, err := m.kind(acct.Kind)
	if err != nil {
		return signin.Result{}, err
	}

	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return signin.Result{}, err
	}

	if in.HasSecret() {
		return signIn(ctx, kind, method, in, &acct, creds, m.http)
	}

	edited, err := kind.Revise(&acct, in)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The kind's refusal says what failed.
	}

	return check(ctx, creds, kind, &edited, m.http)
}

// EditSignIn takes the last step of a sign-in [Manager.BeginAgain] started for the source with
// key, then edits the source as [Manager.EditServer] does: it gives it name and stores what the
// sign-in found through [RecordAgain]. A cancel stops the step but not the edit that follows it.
//
// Parameters:
//   - ctx: bounds the step.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - flow: the sign-in, whose prompts the user was shown. EditSignIn closes it.
//
// Returns:
//   - source.Connection: the source's new connection.
//   - error: the sign-in's failure, or the failure of [Manager.EditServer].
func (m *Manager) EditSignIn(ctx context.Context, key, name string, flow signin.Flow) (source.Connection, error) {
	found, ctx, cancel, err := approved(ctx, flow)
	if err != nil {
		return source.Connection{}, err
	}

	defer cancel()

	return m.EditServer(ctx, key, name, func(creds secrets.Store, acct *Account) (Account, error) {
		return RecordAgain(ctx, m.db, creds, acct, &found)
	})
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
//   - source.Connection: the server's new connection.
//   - error: the secrets store failure, [ErrNoAccount], a name [CheckRename] refuses, or the
//     failure of update or of the rename.
func (m *Manager) EditServer(ctx context.Context, key, name string, update Change) (source.Connection, error) {
	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return source.Connection{}, err
	}

	edited, err := m.EditWith(ctx, key, name, creds, update)
	if err != nil {
		return source.Connection{}, err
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
//   - source.Connection: the server's new connection.
//   - error: the secrets store failure, [ErrNoAccount], or the failure of update.
func (m *Manager) Relink(ctx context.Context, key string, update Change) (source.Connection, error) {
	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return source.Connection{}, err
	}

	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return source.Connection{}, err
	}

	relinked, err := update(creds, &acct)
	if err != nil {
		return source.Connection{}, err
	}

	return m.Enlist(ctx, creds, &relinked), nil
}

// Rename gives the source with key a new name, once the name is free, which the registry lists.
// Its credentials and its player stay as they are, so a source that spends its refresh tokens
// goes on.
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
	renamed, err := m.EditWith(ctx, key, name, nil, keep)
	if err != nil {
		return Account{}, err
	}

	m.registry.Rename(key, renamed.DisplayName())

	return renamed, nil
}

// RenameSource gives a server a new name and builds its server again, as the Plex edit does.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the server's key.
//   - name: the new name.
//
// Returns:
//   - source.Connection: the server's new connection.
//   - error: a name [CheckRename] refuses, or the rename's failure.
func (m *Manager) RenameSource(ctx context.Context, key, name string) (source.Connection, error) {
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
