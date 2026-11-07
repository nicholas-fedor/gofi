// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// change records a kind's part of a change to an account, such as a new address or a new
// sign-in, and returns the account as stored.
//
// Parameters:
//   - creds: the secrets store, or nil for a source that keeps no credentials.
//   - acct: the account.
//
// Returns:
//   - Account: the account as stored.
//   - error: the failure to record the change.
type change func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error)

// Edit edits the source with key through [accounts.Revise]. It checks a new name before anything changes
// and records the edit. It renames the source when the name changed. Then it builds the source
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
//   - error: the secrets store failure, [accounts.ErrNoAccount], a name [accounts.CheckRename] refuses,
//     [ErrUnknownKind], or the failure of [accounts.Revise] or of the rename.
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

	revise := func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		kind, kindErr := m.kind(acct.Kind)
		if kindErr != nil {
			return accounts.Account{}, kindErr
		}

		return accounts.Revise(ctx, m.db, creds, kind, acct, method, in, m.http)
	}

	edited, err := m.apply(ctx, key, name, creds, revise)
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
//   - error: [accounts.ErrNoAccount], the secrets store failure, or [secrets.ErrNotFound] for a field the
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

// TestEdit signs in to the source with key as [Manager.Edit] would, and stores nothing. An edit
// that gives a secret signs in again with method. Any other edit signs in with the stored
// credentials at the address and as the user the edit leaves.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - method: the sign-in method for an edit that gives a secret.
//   - in: what the edit gives.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: [accounts.ErrNoAccount], [ErrUnknownKind], [accounts.ErrBadURL],
//     [accounts.ErrURLSecrets], the secrets store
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
		//nolint:wrapcheck // accounts errors already say what failed.
		return accounts.SignIn(ctx, kind, method, in, &acct, creds, m.http)
	}

	edited, err := kind.Revise(&acct, in)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The kind's refusal says what failed.
	}

	//nolint:wrapcheck // accounts errors already say what failed.
	return accounts.Check(ctx, creds, kind, &edited, m.http)
}

// EditSignIn takes the last step of a sign-in [Manager.BeginAgain] started for the source with
// key. Then it gives the source name once the name is free. It stores what the sign-in found
// through [accounts.RecordAgain] and builds the source again. A cancel stops the step but not the edit
// that follows it.
//
// Parameters:
//   - ctx: bounds the step.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - flow: the sign-in, whose prompts the user was shown. EditSignIn closes it.
//
// Returns:
//   - source.Connection: the source's new connection.
//   - error: the sign-in's failure, the secrets store failure, [accounts.ErrNoAccount], a name
//     [accounts.CheckRename] refuses, or the failure to store the sign-in.
func (m *Manager) EditSignIn(ctx context.Context, key, name string, flow signin.Flow) (source.Connection, error) {
	found, ctx, cancel, err := approved(ctx, flow)
	if err != nil {
		return source.Connection{}, err
	}

	defer cancel()

	return m.rebuild(ctx, key, name, func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		return accounts.RecordAgain(ctx, m.db, creds, acct, &found)
	})
}

// Rename gives the source with key a new name once the name is free. The registry lists the new
// name. The source's credentials and its player stay as they are, so a source that spends its
// refresh tokens goes on.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - Account: the account as stored.
//   - error: [accounts.ErrNoAccount], a name [accounts.CheckRename] refuses, or the rename's failure.
func (m *Manager) Rename(ctx context.Context, key, name string) (accounts.Account, error) {
	renamed, err := m.apply(ctx, key, name, nil, keep)
	if err != nil {
		return accounts.Account{}, err
	}

	m.registry.Rename(key, renamed.DisplayName())

	return renamed, nil
}

// apply checks a new name before anything changes. It records the kind's part of an edit through
// update and renames the account when the name changed.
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
//   - error: [accounts.ErrNoAccount], a name [accounts.CheckRename] refuses, or the failure of update or of the
//     rename.
func (m *Manager) apply(
	ctx context.Context, key, name string, creds secrets.Store, update change,
) (accounts.Account, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return accounts.Account{}, err
	}

	renamed := name != acct.Name
	if renamed {
		err = accounts.CheckRename(ctx, m.db, &acct, name)
		if err != nil {
			return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
		}
	}

	edited, err := update(creds, &acct)
	if err != nil {
		return accounts.Account{}, err
	}

	if !renamed {
		return edited, nil
	}

	return accounts.Rename(ctx, m.db, &edited, name) //nolint:wrapcheck // accounts errors already say what failed.
}

// rebuild edits a source. It checks a new name before anything changes. It records the kind's
// part of the edit through update and renames the account when the name changed. Then it builds
// the source again and lists it in the registry with its player in place of the old one.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - name: the new name, or the current one.
//   - update: records the kind's part of the edit.
//
// Returns:
//   - source.Connection: the source's new connection.
//   - error: the secrets store failure, [accounts.ErrNoAccount], a name [accounts.CheckRename] refuses, or the
//     failure of update or of the rename.
func (m *Manager) rebuild(ctx context.Context, key, name string, update change) (source.Connection, error) {
	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return source.Connection{}, err
	}

	edited, err := m.apply(ctx, key, name, creds, update)
	if err != nil {
		return source.Connection{}, err
	}

	return m.Enlist(ctx, creds, &edited), nil
}

// keep records nothing, for an edit that only renames the account.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - Account: the account as it is.
//   - error: nil.
func keep(_ secrets.Store, acct *accounts.Account) (accounts.Account, error) {
	return *acct, nil
}
