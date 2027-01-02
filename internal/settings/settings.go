// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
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

// Settings reads and writes settings in the store, and is safe for concurrent use.
type Settings struct {
	store    *store.Store
	registry *Registry
	now      func() time.Time
	// watchers receive a value after each change.
	watchers []*watcher
	// again paces the reads that follow a failed one.
	again reread
	// mu guards watchers and again.
	mu sync.Mutex
}

// Lister reads settings. It reads the running gofi's over its socket ([Remote]), those in the
// database while no gofi runs ([Settings]), or every default before gofi first opened the data
// directory ([Defaults]).
type Lister interface {
	// Get returns the value of key.
	Get(ctx context.Context, key string) (Value, error)
	// List returns every setting's value, in registry order.
	List(ctx context.Context) ([]Value, error)
}

// Service changes settings through the running gofi, which applies each change at once ([Remote]).
// Or it changes them in the database while no gofi runs ([Settings]).
type Service interface {
	Lister
	// Set validates the arguments for the setting and stores the result.
	Set(ctx context.Context, key string, args []string) (Value, error)
	// Reset restores key to its default, or every setting when key is "".
	Reset(ctx context.Context, key string) error
	// SetAll validates and stores several settings in one write, returning the keys set.
	SetAll(ctx context.Context, values map[string][]string) ([]string, error)
}

// Setter stores one setting.
type Setter interface {
	// Set validates the arguments for the setting and stores the result.
	Set(ctx context.Context, key string, args []string) (Value, error)
}

// Values holds the value of each setting by key.
type Values map[string]Value

// Canonical texts of the boolean settings.
const (
	// TextTrue is a boolean setting that is on.
	TextTrue = "true"
	// TextFalse is a boolean setting that is off.
	TextFalse = "false"
)

// errWrongKind is returned by a typed getter used on a setting of another kind.
var errWrongKind = errors.New("setting has a different type")

// The settings of a database are read and changed as the commands ask, and stored one at a time as
// the Settings view stores them.
var (
	_ Service = (*Settings)(nil)
	_ Setter  = (*Settings)(nil)
)

// New returns settings backed by st and defined by registry.
//
// Parameters:
//   - st: the database.
//   - registry: the settings there are.
//
// Returns:
//   - *Settings: the settings.
func New(st *store.Store, registry *Registry) *Settings {
	return &Settings{
		store: st, registry: registry, now: time.Now, watchers: nil,
		again: reread{signaled: time.Time{}, keys: nil, wait: firstReread}, mu: sync.Mutex{},
	}
}

// DefaultValues returns every built-in setting at its default, which the Settings view shows until
// the settings are read.
//
// Returns:
//   - Values: the defaults, by key.
func DefaultValues() Values {
	defs := Builtin().Defs()
	values := make(Values, len(defs))

	for _, def := range defs {
		values[def.Key] = Value{Text: def.Default, Def: def, Default: true}
	}

	return values
}

// WithoutFolder returns the music folders without one of them.
//
// Parameters:
//   - folders: the music folders.
//   - folder: the folder to leave out.
//
// Returns:
//   - []string: the other folders, in their order.
func WithoutFolder(folders []string, folder string) []string {
	return slices.DeleteFunc(slices.Clone(folders), func(each string) bool { return each == folder })
}

// Display formats the value for people, with path lists one per line.
//
// Returns:
//   - string: the text to show.
func (v *Value) Display() string {
	if v.Def.Kind != kindPaths {
		return v.Text
	}

	decoded, err := v.Def.decode(v.Text)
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
//
// Parameters:
//   - ctx: bounds the read.
//   - key: the setting's key.
//
// Returns:
//   - Value: the stored value, or the default when none is stored.
//   - error: [ErrUnknownKey], or the read failure.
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
		s.unread(ctx, key)

		return Value{}, fmt.Errorf("read setting %s: %w", key, err)
	default:
		return Value{Text: text, Def: def, Default: false}, nil
	}
}

// List returns every setting's value, in registry order. Stored keys this gofi does not know are
// left out but kept in the database.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - []Value: the values, with the default for each setting that has none stored.
//   - error: the read failure.
func (s *Settings) List(ctx context.Context) ([]Value, error) {
	defs := s.registry.Defs()

	stored, err := s.stored(ctx)
	if err != nil {
		keys := make([]string, 0, len(defs))
		for i := range defs {
			keys = append(keys, defs[i].Key)
		}

		s.unread(ctx, keys...)

		return nil, err
	}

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
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - map[string]string: the canonical text of each stored setting, by key.
//   - error: the read failure.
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

// Bounds returns the range a number setting must lie in.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - lo: the least value, or 0 when the setting has no range.
//   - hi: the greatest value, or 0 when the setting has no range.
//
//nolint:nonamedreturns // Same-type returns need names.
func (v Values) Bounds(key string) (lo, hi float64) {
	if limits := v[key].Def.Bounds; limits != nil {
		return limits.Min, limits.Max
	}

	return 0, 0
}

// Folders returns the music folders, the value of local.paths.
//
// Returns:
//   - []string: the folders, or nil when the setting holds none.
func (v Values) Folders() []string {
	value := v[LocalPathsKey]

	decoded, err := value.Def.decode(value.Text)
	if err != nil {
		return nil
	}

	paths, ok := decoded.([]string)
	if !ok {
		return nil
	}

	return paths
}

// Number returns the value of a number setting.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - float64: the value, or 0 when it is not a number.
func (v Values) Number(key string) float64 {
	number, err := strconv.ParseFloat(v[key].Text, 64)
	if err != nil {
		return 0
	}

	return number
}

// On returns the value of a boolean setting.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - bool: whether the setting is on.
func (v Values) On(key string) bool {
	return v[key].Text == TextTrue
}

// Text returns the canonical text of a setting.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - string: the text, or "" for a setting that is not among the values.
func (v Values) Text(key string) string {
	return v[key].Text
}
