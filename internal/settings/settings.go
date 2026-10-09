// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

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

// Settings reads and writes settings in the store.
type Settings struct {
	store    *store.Store
	registry *Registry
	now      func() time.Time
}

// ErrWrongKind is returned by a typed getter used on a setting of another kind.
var ErrWrongKind = errors.New("setting has a different type")

// New returns settings backed by st and defined by registry.
func New(st *store.Store, registry *Registry) *Settings {
	return &Settings{store: st, registry: registry, now: time.Now}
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

// Export writes every setting as TOML, grouped into tables by the first part of each key.
func (s *Settings) Export(ctx context.Context, writer io.Writer) error {
	values, err := s.List(ctx)
	if err != nil {
		return err
	}

	doc := make(map[string]any)

	for _, value := range values {
		decoded, decodeErr := value.Def.Decode(value.Text)
		if decodeErr != nil {
			return decodeErr
		}

		setNested(doc, strings.Split(value.Def.Key, "."), decoded)
	}

	out, err := toml.Marshal(doc)
	if err != nil {
		return fmt.Errorf("export settings: %w", err)
	}

	_, err = writer.Write(out)
	if err != nil {
		return fmt.Errorf("export settings: %w", err)
	}

	return nil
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

// Import reads TOML written by Export and applies it in one transaction. Every value is
// validated before anything is written. It returns the keys it set, sorted.
func (s *Settings) Import(ctx context.Context, r io.Reader) ([]string, error) {
	var doc map[string]any

	err := toml.NewDecoder(r).Decode(&doc)
	if err != nil {
		return nil, fmt.Errorf("import settings: %w", err)
	}

	flat := make(map[string]any)
	flatten("", doc, flat)

	parsed := make(map[string]string, len(flat))
	defs := make(map[string]Def, len(flat))

	for key, raw := range flat {
		def, lookupErr := s.registry.Lookup(key)
		if lookupErr != nil {
			return nil, fmt.Errorf("import settings: %w", lookupErr)
		}

		args, argsErr := importArgs(key, raw)
		if argsErr != nil {
			return nil, fmt.Errorf("import settings: %w", argsErr)
		}

		text, parseErr := def.Parse(args)
		if parseErr != nil {
			return nil, fmt.Errorf("import settings: %w", parseErr)
		}

		parsed[key], defs[key] = text, def
	}

	keys := slices.Sorted(maps.Keys(parsed))

	err = s.store.Write(ctx, func(tx *sql.Tx) error {
		for _, key := range keys {
			def := defs[key]

			putErr := s.put(ctx, tx, &def, parsed[key])
			if putErr != nil {
				return putErr
			}
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("import settings: %w", err)
	}

	return keys, nil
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

	return Value{Text: text, Def: def, Default: text == def.Default}, nil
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

// setNested stores value under the path of keys, creating tables as needed.
func setNested(doc map[string]any, path []string, value any) {
	for _, part := range path[:len(path)-1] {
		next, ok := doc[part].(map[string]any)
		if !ok {
			next = make(map[string]any)
			doc[part] = next
		}

		doc = next
	}

	doc[path[len(path)-1]] = value
}

// flatten turns nested tables into dotted keys.
func flatten(prefix string, doc, out map[string]any) {
	for key, value := range doc {
		full := dotted(prefix, key)

		if table, ok := value.(map[string]any); ok {
			flatten(full, table, out)

			continue
		}

		out[full] = value
	}
}

// dotted joins key to prefix with a dot, or returns key alone when prefix is empty.
func dotted(prefix, key string) string {
	if prefix == "" {
		return key
	}

	return prefix + "." + key
}

// importArgs converts a decoded TOML value to the arguments Parse expects.
func importArgs(key string, raw any) ([]string, error) {
	switch typedValue := raw.(type) {
	case string:
		return []string{typedValue}, nil
	case int64:
		return []string{strconv.FormatInt(typedValue, 10)}, nil
	case bool:
		return []string{strconv.FormatBool(typedValue)}, nil
	case []any:
		args := make([]string, 0, len(typedValue))

		for _, item := range typedValue {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%w: %s must be a list of text", ErrInvalidValue, key)
			}

			args = append(args, text)
		}

		return args, nil
	default:
		return nil, fmt.Errorf("%w: %s has an unsupported type", ErrInvalidValue, key)
	}
}
