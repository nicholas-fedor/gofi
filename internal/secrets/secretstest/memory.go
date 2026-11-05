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
// with [secrets.ErrUnavailable], like a keyring with no session bus. It counts its writes, as
// the secrets file seals itself once for each.
type Memory struct {
	// items holds the stored values.
	items map[string]secrets.Secret
	// writes counts the calls to Set and Delete that changed the items.
	writes int
	// mu guards items, writes and down.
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
	return &Memory{items: map[string]secrets.Secret{}, writes: 0, mu: sync.Mutex{}, down: false}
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

// Delete removes items in one write. Removing no items does nothing.
//
// Parameters:
//   - ctx: unused beyond the up check.
//   - items: the item names.
//
// Returns:
//   - error: [secrets.ErrUnavailable] while down.
func (m *Memory) Delete(ctx context.Context, items ...string) error {
	if len(items) == 0 {
		return nil
	}

	err := m.Check(ctx)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, item := range items {
		delete(m.items, item)
	}

	m.writes++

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

// Set stores items in one write. Storing no items does nothing.
//
// Parameters:
//   - ctx: unused beyond the up check.
//   - items: the values by item name.
//
// Returns:
//   - error: [secrets.ErrUnavailable] while down.
func (m *Memory) Set(ctx context.Context, items map[string]secrets.Secret) error {
	if len(items) == 0 {
		return nil
	}

	err := m.Check(ctx)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	maps.Copy(m.items, items)

	m.writes++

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

// Writes returns how many calls to Set and Delete changed the items, for assertions.
//
// Returns:
//   - int: the writes.
func (m *Memory) Writes() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.writes
}
