// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// Value is a setting's current value.
type Value struct {
	// Text is the canonical text of the value.
	Text string
	// Def is the setting's definition.
	Def Def
	// Default reports whether the value is the default because none was set.
	Default bool
}

// Settings reads and writes settings in the store. It is safe for concurrent use.
type Settings struct {
	store    *store.Store
	registry *Registry
	now      func() time.Time
	// watchers receive a value after each change, as [Settings.Changes] hands them out.
	watchers []chan struct{}
	// mu guards watchers.
	mu sync.Mutex
}

// ErrWrongKind is returned by a typed getter used on a setting of another kind.
var ErrWrongKind = errors.New("setting has a different type")

// New returns settings backed by st and defined by registry.
func New(st *store.Store, registry *Registry) *Settings {
	return &Settings{store: st, registry: registry, now: time.Now, watchers: nil, mu: sync.Mutex{}}
}

// Display formats the value for people. Path lists are shown one per line.
func (v *Value) Display() string {
	if v.Def.Kind != KindPaths {
		return v.Text
	}

	decoded, err := v.Def.Decode(v.Text)
	if err != nil {
		return v.Text
	}

	paths, ok := decoded.([]string)
	if !ok {
		return v.Text
	}

	return strings.Join(paths, "\n")
}

// Bool returns the value of a boolean setting.
func (s *Settings) Bool(ctx context.Context, key string) (bool, error) {
	return typed[bool](ctx, s, key, KindBool)
}

// Get returns the value of key.
func (s *Settings) Get(ctx context.Context, key string) (Value, error) {
	def, err := s.registry.Lookup(key)
	if err != nil {
		return Value{}, err
	}

	var text string

	err = s.store.Read().QueryRowContext(ctx,
		"SELECT value FROM settings WHERE key = ?", key).Scan(&text)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Value{Text: def.Default, Def: def, Default: true}, nil
	case err != nil:
		return Value{}, fmt.Errorf("read setting %s: %w", key, err)
	default:
		return Value{Text: text, Def: def, Default: false}, nil
	}
}

// Int returns the value of an integer setting.
func (s *Settings) Int(ctx context.Context, key string) (int, error) {
	return typed[int](ctx, s, key, KindInt)
}

// List returns every setting's value, in registry order. Stored keys this gofi does not know
// are left out but kept in the database.
func (s *Settings) List(ctx context.Context) ([]Value, error) {
	stored, err := s.stored(ctx)
	if err != nil {
		return nil, err
	}

	defs := s.registry.Defs()
	values := make([]Value, 0, len(defs))

	for _, def := range defs {
		text, ok := stored[def.Key]
		if !ok {
			values = append(values, Value{Text: def.Default, Def: def, Default: true})

			continue
		}

		values = append(values, Value{Text: text, Def: def, Default: false})
	}

	return values, nil
}

// Paths returns the value of a path list setting.
func (s *Settings) Paths(ctx context.Context, key string) ([]string, error) {
	return typed[[]string](ctx, s, key, KindPaths)
}

// stored returns every stored key and value.
func (s *Settings) stored(ctx context.Context) (map[string]string, error) {
	rows, err := s.store.Read().QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}

	defer rows.Close()

	stored := make(map[string]string)

	for rows.Next() {
		var key, text string

		err = rows.Scan(&key, &text)
		if err != nil {
			return nil, fmt.Errorf("read settings: %w", err)
		}

		stored[key] = text
	}

	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}

	return stored, nil
}

// typed reads key and decodes it as T.
//
//nolint:ireturn // T is the concrete type each caller names, not an interface.
func typed[T any](ctx context.Context, s *Settings, key string, kind Kind) (T, error) {
	var zero T

	value, err := s.Get(ctx, key)
	if err != nil {
		return zero, err
	}

	if value.Def.Kind != kind {
		return zero, fmt.Errorf("%w: %s", ErrWrongKind, key)
	}

	decoded, err := value.Def.Decode(value.Text)
	if err != nil {
		return zero, err
	}

	out, ok := decoded.(T)
	if !ok {
		return zero, fmt.Errorf("%w: %s", ErrWrongKind, key)
	}

	return out, nil
}
