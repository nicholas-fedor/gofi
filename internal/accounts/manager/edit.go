// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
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

// Edit edits the source with key through [accounts.Revise], after its kind checks what the edit
// gives. It checks a new name before anything changes and records the edit. It deletes the
// credentials the kind's plan of the edit forgets. It renames the source when the name changed.
// Then it builds the source again and registers its player in place of the old one. The secrets
// store opens for an edit that gives a secret or forgets credentials, and for a source that keeps
// credentials of a kind that reaches the store for more than a sign-in. Any other edit builds the
// source with the store only when it is open already.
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
//   - error: the secrets store failure, [accounts.ErrNoAccount], a name [accounts.CheckRename]
//     refuses, [ErrUnknownKind], the kind's refusal of the edit, or the failure of
//     [accounts.Revise], of the forget or of the rename.
func (m *Manager) Edit(ctx context.Context, key, name, method string, in *signin.Inputs) (source.Connection, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return source.Connection{}, err
	}

	kind, plan, err := m.plan(&acct, in)
	if err != nil {
		return source.Connection{}, err
	}

	creds, err := m.editStore(ctx, &acct, kind, in, &plan)
	if err != nil {
		return source.Connection{}, err
	}

	revise := func(creds secrets.Store, acct *accounts.Account) (accounts.Account, error) {
		if plan.Forget == nil {
			return accounts.Revise(ctx, m.db, creds, kind, acct, method, in, m.http)
		}

		edited, reviseErr := kind.Revise(acct, in)
		if reviseErr != nil {
			return accounts.Account{}, reviseErr //nolint:wrapcheck // The kind's refusal says what failed.
		}

		return forget(ctx, m.db, creds, &edited, plan.Forget)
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

// PlanEdit plans an edit of the source with key, as its kind plans it, once the kind took what
// the edit gives. The plan says whether the edit signs in again through a flow the caller shows,
// with [Manager.BeginAgain] and [Manager.EditSignIn], or revises the source with [Manager.Edit].
//
// Parameters:
//   - ctx: bounds the query.
//   - key: the source's key.
//   - in: what the edit gives, and whether the user asks it to sign in again.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: [accounts.ErrNoAccount], [ErrUnknownKind], the kind's refusal, or the query failure.
func (m *Manager) PlanEdit(ctx context.Context, key string, in *signin.Inputs) (accounts.EditPlan, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return accounts.EditPlan{}, err
	}

	_, plan, err := m.plan(&acct, in)

	return plan, err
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

	kind, err := m.connector.Kind(acct.Kind)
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

	// A source of a kind no driver declares shows its kind capitalized.
	label := ""

	decl, err := m.connector.Declaration(renamed.Kind)
	if err == nil {
		label = decl.Label
	}

	m.registry.Rename(key, renamed.DisplayName(label))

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

// plan has the account's kind check what an edit gives and plan the edit.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - accounts.Kind: the account's kind.
//   - accounts.EditPlan: the plan.
//   - error: [ErrUnknownKind], or the kind's refusal.
//
//nolint:ireturn // The manager holds each kind by its contract.
func (m *Manager) plan(acct *accounts.Account, in *signin.Inputs) (accounts.Kind, accounts.EditPlan, error) {
	kind, err := m.connector.Kind(acct.Kind)
	if err != nil {
		return nil, accounts.EditPlan{}, err
	}

	err = kind.CheckEdit(acct, in)
	if err != nil {
		return nil, accounts.EditPlan{}, err //nolint:wrapcheck // The kind's refusal says what failed.
	}

	plan, err := kind.PlanEdit(acct, in)
	if err != nil {
		return nil, accounts.EditPlan{}, err //nolint:wrapcheck // The kind's refusal says what failed.
	}

	return kind, plan, nil
}

// forget records an edit that leaves a sign-in, and deletes the credential fields the sign-in kept
// from the secrets store and the record. The account keeps the rest of its credentials. An edit
// that has no fields to delete records the account alone.
//
// Parameters:
//   - ctx: bounds the reads and the writes.
//   - db: the database.
//   - creds: the secrets store, or nil for an account that keeps no credentials.
//   - acct: the account after the edit.
//   - fields: the fields to delete.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [secrets.ErrUnavailable] for credentials to delete with no store, or the secrets or
//     database failure.
func forget(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, fields []string,
) (accounts.Account, error) {
	if len(fields) == 0 {
		return accounts.Update(ctx, db, acct) //nolint:wrapcheck // accounts errors already say what failed.
	}

	if creds == nil {
		return accounts.Account{}, fmt.Errorf("delete the credentials of %s: %w", acct.Name, secrets.ErrUnavailable)
	}

	kept := *acct

	kept.Fields = slices.DeleteFunc(slices.Clone(acct.Fields), func(field string) bool {
		return slices.Contains(fields, field)
	})

	stored, err := accounts.Credentials(ctx, creds, &kept)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return accounts.Relink(ctx, db, creds, acct, stored) //nolint:wrapcheck // accounts errors already say what failed.
}

// editStore returns the secrets store an edit reaches. It opens the store for an edit that gives
// a secret or forgets credentials, and for a source that keeps credentials of a kind that reaches
// the store for more than a sign-in. Any other edit gets the store only when it is open already.
//
// Parameters:
//   - ctx: bounds opening the store.
//   - acct: the account.
//   - kind: the account's kind.
//   - in: what the edit gives.
//   - plan: the kind's plan of the edit.
//
// Returns:
//   - secrets.Store: the store, or nil when the edit needs none and none is open.
//   - error: the failure to open the store.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func (m *Manager) editStore(
	ctx context.Context, acct *accounts.Account, kind accounts.Kind, in *signin.Inputs, plan *accounts.EditPlan,
) (secrets.Store, error) {
	keeps := len(acct.Fields) > 0 && !kind.Declaration().StoreOnSignIn
	if !keeps && !in.HasSecret() && len(plan.Forget) == 0 {
		return m.creds.Held(), nil
	}

	return m.OpenSecrets(ctx)
}
