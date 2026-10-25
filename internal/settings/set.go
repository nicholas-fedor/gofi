// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
)

// Reset restores key to its default. An empty key resets every known setting and keeps keys
// this gofi does not know.
func (s *Settings) Reset(ctx context.Context, key string) error {
	keys := []string{key}

	if key == "" {
		keys = keys[:0]
		for _, def := range s.registry.Defs() {
			keys = append(keys, def.Key)
		}
	} else {
		_, err := s.registry.Lookup(key)
		if err != nil {
			return err
		}
	}

	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		for _, k := range keys {
			_, err := tx.ExecContext(ctx, "DELETE FROM settings WHERE key = ?", k)
			if err != nil {
				return fmt.Errorf("delete %s: %w", k, err)
			}
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("reset settings: %w", err)
	}

	s.changed(keys...)

	return nil
}

// Set validates args for key and stores the result. A value equal to the default is stored as
// unset.
func (s *Settings) Set(ctx context.Context, key string, args []string) (Value, error) {
	def, err := s.registry.Lookup(key)
	if err != nil {
		return Value{}, err
	}

	text, err := def.Parse(args)
	if err != nil {
		return Value{}, err
	}

	err = s.store.Write(ctx, func(tx *sql.Tx) error {
		return s.put(ctx, tx, &def, text)
	})
	if err != nil {
		return Value{}, fmt.Errorf("set %s: %w", key, err)
	}

	s.changed(key)

	return Value{Text: text, Def: def, Default: text == def.Default}, nil
}

// SetAll validates the arguments of every key in values and stores the results in one
// transaction, so either every value is stored or none is. A value equal to its default is
// stored as unset. Watchers hear of the change once.
//
// Parameters:
//   - ctx: bounds the write.
//   - values: the arguments of each setting, by key, as [Settings.Set] takes them.
//
// Returns:
//   - []string: the keys set, sorted.
//   - error: [ErrUnknownKey] or [ErrInvalidValue] before anything is written, or the write
//     failure.
func (s *Settings) SetAll(ctx context.Context, values map[string][]string) ([]string, error) {
	keys := slices.Sorted(maps.Keys(values))
	defs := make([]Def, 0, len(keys))
	texts := make([]string, 0, len(keys))

	for _, key := range keys {
		def, err := s.registry.Lookup(key)
		if err != nil {
			return nil, err
		}

		text, err := def.Parse(values[key])
		if err != nil {
			return nil, err
		}

		defs, texts = append(defs, def), append(texts, text)
	}

	err := s.store.Write(ctx, func(tx *sql.Tx) error {
		for i := range defs {
			putErr := s.put(ctx, tx, &defs[i], texts[i])
			if putErr != nil {
				return putErr
			}
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("set settings: %w", err)
	}

	s.changed(keys...)

	return keys, nil
}

// put stores text for def inside tx.
func (s *Settings) put(ctx context.Context, tx *sql.Tx, def *Def, text string) error {
	if text == def.Default {
		_, err := tx.ExecContext(ctx, "DELETE FROM settings WHERE key = ?", def.Key)
		if err != nil {
			return fmt.Errorf("write setting %s: %w", def.Key, err)
		}

		return nil
	}

	_, err := tx.ExecContext(ctx,
		`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		def.Key, text, s.now().Unix())
	if err != nil {
		return fmt.Errorf("write setting %s: %w", def.Key, err)
	}

	return nil
}
