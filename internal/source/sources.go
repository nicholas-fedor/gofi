// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Source opens items by reference.
type Source interface {
	// Open returns the stream for ref. The caller closes it.
	Open(ctx context.Context, ref string) (*media.Stream, error)
}

// Registry holds the player of each source by the source's key. It is safe for concurrent use,
// so a server the user adds while gofi runs registers beside the controller's opens.
type Registry struct {
	// players holds the players by key.
	players map[string]Player
	// mu guards players.
	mu sync.RWMutex
}

// ErrUnknownSource is returned for an item whose source is not registered.
var ErrUnknownSource = errors.New("unknown source")

// ErrSignIn is matched by every failure that signing in to a source again fixes, such as
// credentials missing from the secrets store, credentials the service refuses, or a sign-in the
// service revoked. Sources wrap such failures with it, so callers tell them apart with
// [errors.Is] whatever the source's kind.
var ErrSignIn = errors.New("sign in again")

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{players: make(map[string]Player), mu: sync.RWMutex{}}
}

// Lookup returns the player registered under key.
//
// Parameters:
//   - key: the source's key, such as local or subsonic:3.
//
// Returns:
//   - Player: the player.
//   - error: [ErrUnknownSource] when nothing is registered under key.
func (r *Registry) Lookup(key string) (Player, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	player, ok := r.players[key]
	if !ok {
		return Player{}, fmt.Errorf("%w: %q", ErrUnknownSource, key)
	}

	return player, nil
}

// Register adds the player of a source under its key, in place of any there.
//
// Parameters:
//   - key: the source's key.
//   - player: the source's player.
func (r *Registry) Register(key string, player Player) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.players[key] = player
}
