// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Keeper keeps a session's refresh token.
type Keeper interface {
	// Stored returns the refresh token kept now.
	//
	// Parameters:
	//   - ctx: bounds the read.
	//
	// Returns:
	//   - secrets.Secret: the token.
	//   - error: the read's failure.
	Stored(ctx context.Context) (secrets.Secret, error)
	// Keep keeps the refresh token that replaced the one a renewal spent.
	//
	// Parameters:
	//   - ctx: bounds the write.
	//   - refresh: the new refresh token.
	//
	// Returns:
	//   - error: the write failure.
	Keep(ctx context.Context, refresh secrets.Secret) error
}

// StoreKeeper keeps an account's refresh token in the secrets store, in its one item.
type StoreKeeper struct {
	// Creds is the secrets store.
	Creds secrets.Store
	// Item is the refresh token's item, such as [secrets.Item] gives.
	Item string
}

// MemoryKeeper keeps a refresh token in memory, for a sign-in that has no account yet, and keeps
// none as its zero value. It is safe for concurrent use.
type MemoryKeeper struct {
	// token is the refresh token.
	token secrets.Secret
	// mu guards token.
	mu sync.Mutex
}

var (
	// The secrets store keeps an account's refresh token.
	_ Keeper = StoreKeeper{Creds: nil, Item: ""}
	// Memory keeps a sign-in's refresh token.
	_ Keeper = (*MemoryKeeper)(nil)
)

// Keep stores the refresh token in the keeper's item.
//
// Parameters:
//   - ctx: bounds the write.
//   - refresh: the new refresh token.
//
// Returns:
//   - error: the store's failure.
func (k StoreKeeper) Keep(ctx context.Context, refresh secrets.Secret) error {
	items := map[string]secrets.Secret{k.Item: refresh}

	return k.Creds.Set(ctx, items) //nolint:wrapcheck // The session says what failed.
}

// Stored reads the refresh token from the keeper's item.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - secrets.Secret: the token.
//   - error: the store's failure.
func (k StoreKeeper) Stored(ctx context.Context) (secrets.Secret, error) {
	return k.Creds.Get(ctx, k.Item) //nolint:wrapcheck // The session says what failed.
}

// Drop forgets the refresh token, once a store keeps it or the sign-in ends.
func (k *MemoryKeeper) Drop() {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.token = secrets.Secret{}
}

// Keep holds the refresh token in memory.
//
// Parameters:
//   - refresh: the new refresh token.
//
// Returns:
//   - error: nil.
func (k *MemoryKeeper) Keep(_ context.Context, refresh secrets.Secret) error {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.token = refresh

	return nil
}

// Stored returns the refresh token held.
//
// Returns:
//   - secrets.Secret: the token, or empty when none is held.
//   - error: nil.
func (k *MemoryKeeper) Stored(context.Context) (secrets.Secret, error) {
	k.mu.Lock()
	defer k.mu.Unlock()

	return k.token, nil
}
