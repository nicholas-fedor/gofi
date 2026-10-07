// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secretstest

import (
	"context"
	"maps"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Memory is a [secrets.Store] that keeps items in memory. Setting Down makes every call fail
// with [secrets.ErrUnavailable], like a keyring with no session bus.
type Memory struct {
	// items holds the stored values.
	items map[string]secrets.Secret
	// mu guards items and down.
	mu sync.Mutex
	// down makes every call fail.
	down bool
}

var _ secrets.Store = (*Memory)(nil)

// NewMemory returns an empty store.
//
// Returns:
//   - *Memory: the store.
func NewMemory() *Memory {
	return &Memory{items: map[string]secrets.Secret{}, mu: sync.Mutex{}, down: false}
}

// Check reports whether the store is up.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - error: [secrets.ErrUnavailable] while down.
func (m *Memory) Check(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.down {
		return secrets.ErrUnavailable
	}

	return nil
}

// Delete removes an item.
//
// Parameters:
//   - ctx: unused beyond the up check.
//   - item: the item name.
//
// Returns:
//   - error: [secrets.ErrUnavailable] while down.
func (m *Memory) Delete(ctx context.Context, item string) error {
	err := m.Check(ctx)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.items, item)

	return nil
}

// Get returns an item.
//
// Parameters:
//   - ctx: unused beyond the up check.
//   - item: the item name.
//
// Returns:
//   - secrets.Secret: the value.
//   - error: [secrets.ErrNotFound], or [secrets.ErrUnavailable] while down.
func (m *Memory) Get(ctx context.Context, item string) (secrets.Secret, error) {
	err := m.Check(ctx)
	if err != nil {
		return secrets.Secret{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	value, ok := m.items[item]
	if !ok {
		return secrets.Secret{}, secrets.ErrNotFound
	}

	return value, nil
}

// Items returns a copy of every stored item, for assertions.
//
// Returns:
//   - map[string]secrets.Secret: the items by name.
func (m *Memory) Items() map[string]secrets.Secret {
	m.mu.Lock()
	defer m.mu.Unlock()

	return maps.Clone(m.items)
}

// Set stores an item.
//
// Parameters:
//   - ctx: unused beyond the up check.
//   - item: the item name.
//   - value: the value.
//
// Returns:
//   - error: [secrets.ErrUnavailable] while down.
func (m *Memory) Set(ctx context.Context, item string, value secrets.Secret) error {
	err := m.Check(ctx)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.items[item] = value

	return nil
}

// SetDown makes the store unavailable, or available again.
//
// Parameters:
//   - down: whether every call fails.
func (m *Memory) SetDown(down bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.down = down
}
