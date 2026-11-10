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
	watchers []*watcher
	// mu guards watchers.
	mu sync.Mutex
}

// Lister reads settings, as gofi config list, gofi config get and gofi doctor read them. It reads
// the running gofi's over its socket ([Remote]), those in the database while no gofi runs
// ([Settings]), or every default before gofi first opened the data directory ([Defaults]).
type Lister interface {
	// Get returns the value of key.
	Get(ctx context.Context, key string) (Value, error)
	// List returns every setting's value, in registry order.
	List(ctx context.Context) ([]Value, error)
}

// Service changes settings, as gofi config set, reset and import change them. It changes them
// through the running gofi, which applies each change at once ([Remote]). Or it changes them in the
// database while no gofi runs ([Settings]).
type Service interface {
	Lister
	// Set validates args for key and stores the result.
	Set(ctx context.Context, key string, args []string) (Value, error)
	// Reset restores key to its default, or every setting when key is "".
	Reset(ctx context.Context, key string) error
	// SetAll validates and stores several settings in one write, returning the keys set.
	SetAll(ctx context.Context, values map[string][]string) ([]string, error)
}

// ErrWrongKind is returned by a typed getter used on a setting of another kind.
var ErrWrongKind = errors.New("setting has a different type")

// The settings of a database are read and changed as the commands ask.
var _ Service = (*Settings)(nil)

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
