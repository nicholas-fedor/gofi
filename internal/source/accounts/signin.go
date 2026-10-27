// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Kind signs in to the sources of one kind, such as Subsonic servers.
type Kind interface {
	// Begin starts signing in with one of the kind's methods and what the user gave for it.
	Begin(ctx context.Context, method string, in *signin.Inputs, client *http.Client) (signin.Flow, error)
}

// Record stores the account a sign-in found under name, with its credentials in the secrets
// store, as [Add] does.
//
// Parameters:
//   - ctx: bounds the calls.
//   - db: the store.
//   - creds: the secrets store.
//   - kind: the account's kind, such as [KindSubsonic].
//   - name: the account's name.
//   - found: what the sign-in found.
//
// Returns:
//   - Account: the account as stored.
//   - error: the failure of [Add].
func Record(
	ctx context.Context, db *store.Store, creds secrets.Store, kind, name string, found *signin.Result,
) (Account, error) {
	acct := Account{
		Added: time.Time{}, Kind: kind, Name: name, URL: found.URL, User: found.User, Server: found.Software,
		Extra: found.Extra, Fields: nil, ID: 0, InSearch: true,
	}

	return Add(ctx, db, creds, &acct, found.Secrets)
}

// Test signs in to a source of kind as adding it would, and stores nothing.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - kind: the source's kind, such as [KindSubsonic].
//   - method: the sign-in method, one the kind offers.
//   - in: what the user gave.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: [ErrUnknownKind], or the sign-in's failure.
func (m *Manager) Test(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error) {
	return m.signIn(ctx, kind, method, in)
}

// Add signs in to a source of kind, stores it under a name no source has, built from the name
// the sign-in found, then builds its server and registers its player, as startup does. The
// secrets store opens first, so nothing reaches the service while there is nowhere to keep the
// credentials.
//
// Parameters:
//   - ctx: bounds the calls.
//   - kind: the source's kind, such as [KindSubsonic].
//   - method: the sign-in method, one the kind offers.
//   - in: what the user gave.
//
// Returns:
//   - Connection: the source's connection, whose Err says why its server could not be built
//     when that failed after the add.
//   - signin.Result: what the sign-in found.
//   - error: the secrets store failure, [ErrUnknownKind], the sign-in's failure, or the database
//     or secrets failure. Nothing is stored then.
func (m *Manager) Add(
	ctx context.Context, kind, method string, in *signin.Inputs,
) (Connection, signin.Result, error) {
	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return Connection{}, signin.Result{}, err
	}

	found, err := m.signIn(ctx, kind, method, in)
	if err != nil {
		return Connection{}, signin.Result{}, err
	}

	name, err := m.FreeName(ctx, found.Name)
	if err != nil {
		return Connection{}, signin.Result{}, err
	}

	added, err := Record(ctx, m.db, creds, kind, name, &found)
	if err != nil {
		return Connection{}, signin.Result{}, err
	}

	return m.Enlist(ctx, creds, &added), found, nil
}

// SignInAgain signs in to the source with key again and stores the new credentials and address
// for it, keeping its ID and name, then builds its server again.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - method: the sign-in method, one the source's kind offers.
//   - in: what the user gave.
//
// Returns:
//   - Connection: the source's new connection.
//   - error: the secrets store failure, [ErrNoAccount], [ErrUnknownKind], the sign-in's
//     failure, or the database or secrets failure.
func (m *Manager) SignInAgain(ctx context.Context, key, method string, in *signin.Inputs) (Connection, error) {
	return m.Relink(ctx, key, func(creds secrets.Store, acct *Account) (Account, error) {
		found, err := m.signIn(ctx, acct.Kind, method, in)
		if err != nil {
			return Account{}, err
		}

		again := *acct

		again.URL, again.User, again.Extra = found.URL, found.User, found.Extra

		return Relink(ctx, m.db, creds, &again, found.Secrets)
	})
}

// signIn signs in to a source of kind with method, taking every step of the sign-in.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - kind: the source's kind.
//   - method: the sign-in method.
//   - in: what the user gave.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: [ErrUnknownKind], or the sign-in's failure.
func (m *Manager) signIn(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error) {
	signer, ok := m.kinds[kind]
	if !ok {
		return signin.Result{}, fmt.Errorf("%w: %q", ErrUnknownKind, kind)
	}

	flow, err := signer.Begin(ctx, method, in, m.http)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The kind's failure says what failed.
	}

	found, err := signin.Finish(ctx, flow)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The sign-in's failure says what failed.
	}

	return found, nil
}
