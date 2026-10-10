// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// readOnlySecrets lends source test the stored credentials without letting it change them, so
// the test writes nothing, alongside a running gofi or not. A credential the server's sign-in
// renews, such as the Plex server token plex.tv hands out again, serves the test from memory and
// is not stored, and gofi renews it again the next time it signs in. A delete is refused.
type readOnlySecrets struct {
	// store holds the credentials.
	store secrets.Store
}

// errChangesNoCredential is returned by a delete through the credentials source test reads.
var errChangesNoCredential = errors.New("source test changes no credential")

// The test reads the credentials through the secrets store's methods.
var _ secrets.Store = readOnlySecrets{store: nil}

// Check reports whether the store can be used now.
//
// Parameters:
//   - ctx: bounds the check.
//
// Returns:
//   - error: [secrets.ErrUnavailable], or the store's failure.
func (r readOnlySecrets) Check(ctx context.Context) error {
	return r.store.Check(ctx) //nolint:wrapcheck // The store's errors say what failed.
}

// Delete refuses, because source test changes no credential.
//
// Parameters:
//   - _: the context, which a refusal does not need.
//   - _: the item, which stays.
//
// Returns:
//   - error: errChangesNoCredential.
func (readOnlySecrets) Delete(_ context.Context, _ string) error {
	return errChangesNoCredential
}

// Get returns a stored credential.
//
// Parameters:
//   - ctx: bounds the read.
//   - item: the item name.
//
// Returns:
//   - secrets.Secret: the value.
//   - error: [secrets.ErrNotFound], or the store's failure.
func (r readOnlySecrets) Get(ctx context.Context, item string) (secrets.Secret, error) {
	return r.store.Get(ctx, item) //nolint:wrapcheck // The store's errors say what failed.
}

// Set keeps nothing, so a credential the sign-in renews during the test serves the test alone.
//
// Parameters:
//   - _: the context, which keeping nothing does not need.
//   - _: the item, which keeps its stored value.
//   - _: the renewed value, which is not stored.
//
// Returns:
//   - error: always nil.
func (readOnlySecrets) Set(_ context.Context, _ string, _ secrets.Secret) error {
	return nil
}
