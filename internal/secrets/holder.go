// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"sync"
)

// Holder holds the secrets store of the running gofi: the one opened at startup, the one opened
// when a flow first needs it, or the encrypted secrets file once the user picks it. Everything
// that keeps credentials while gofi runs reads the store through the same holder. When the
// holder switches to another store, each of them reads that store from then on. It is safe for
// concurrent use.
type Holder struct {
	// store is the open store, or nil.
	store Store
	// open opens the store, or is nil when it cannot be opened while gofi runs.
	open Opener
	// keepFile creates or unlocks the encrypted secrets file, asking for its passphrase through ask.
	// It keeps credentials in it from now on and returns its store. It is nil when the holder cannot.
	keepFile func(ctx context.Context, ask Asker) (Store, error)
	// mu guards store.
	mu sync.Mutex
}

// NewHolder returns a holder of store, or of the store open opens when one is needed.
//
// Parameters:
//   - store: the store opened at startup, or nil.
//   - open: opens the store without asking for anything on the terminal, or nil.
//   - keepFile: creates or unlocks the encrypted secrets file and keeps credentials in it from
//     now on, or nil.
//
// Returns:
//   - *Holder: the holder.
func NewHolder(
	store Store,
	open Opener,
	keepFile func(ctx context.Context, ask Asker) (Store, error),
) *Holder {
	return &Holder{store: store, open: open, keepFile: keepFile, mu: sync.Mutex{}}
}

// CheckSecrets opens the store the flows keep credentials in, when startup did not.
//
// Parameters:
//   - ctx: bounds opening the store.
//
// Returns:
//   - error: a failure wrapping [ErrUnavailable] when the keyring cannot be reached, [ErrLocked]
//     or [ErrNoFile] for the secrets file, [ErrNotOpen], or the failure to open the store.
func (h *Holder) CheckSecrets(ctx context.Context) error {
	_, err := h.Open(ctx)

	return err
}

// Held returns the store the holder holds, without opening one.
//
// Returns:
//   - Store: the open store, or nil when none is open yet.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func (h *Holder) Held() Store {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.store
}

// Keep holds store from now on, in place of the store open opens.
//
// Parameters:
//   - store: the store.
func (h *Holder) Keep(store Store) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.store = store
}

// KeepSecretsFile creates or unlocks the encrypted secrets file, asking for its passphrase through
// ask. It holds the file from now on, in place of the store the settings named. Servers whose
// credentials are in that store keep them there, so they need signing in to again.
//
// Parameters:
//   - ctx: bounds the prompts and the settings write.
//   - ask: asks for the passphrase.
//
// Returns:
//   - error: [ErrNotOpen] when the holder cannot open the file, or the failure to create or
//     unlock it.
func (h *Holder) KeepSecretsFile(ctx context.Context, ask Asker) error {
	if h.keepFile == nil {
		return ErrNotOpen
	}

	store, err := h.keepFile(ctx, ask)
	if err != nil {
		return err
	}

	h.Keep(store)

	return nil
}

// Open returns the store, opening it the first time when startup did not. A store that fails
// to open is asked again next time, as a keyring unlocked since may then answer.
//
// Parameters:
//   - ctx: bounds opening the store.
//
// Returns:
//   - Store: the store.
//   - error: [ErrNotOpen] when the store cannot be opened while gofi runs, or the failure to
//     open it.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func (h *Holder) Open(ctx context.Context) (Store, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.store != nil {
		return h.store, nil
	}

	if h.open == nil {
		return nil, ErrNotOpen
	}

	store, err := h.open(ctx)
	if err != nil {
		return nil, err
	}

	h.store = store

	return store, nil
}
