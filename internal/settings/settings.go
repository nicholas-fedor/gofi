// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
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
	// Set validates the arguments for the setting and stores the result.
	Set(ctx context.Context, key string, args []string) (Value, error)
	// Reset restores key to its default, or every setting when key is "".
	Reset(ctx context.Context, key string) error
	// SetAll validates and stores several settings in one write, returning the keys set.
	SetAll(ctx context.Context, values map[string][]string) ([]string, error)
}

// Setter stores one setting, as [Settings] does.
type Setter interface {
	// Set validates the arguments for the setting and stores the result.
	Set(ctx context.Context, key string, args []string) (Value, error)
}

// Values holds the value of each setting by key, as the Settings view shows them.
type Values map[string]Value

// WriteQueue orders the writes of each setting, so they reach the store one at a time and in
// the order they were made. A change made while a write of its setting is in flight waits for it,
// in place of any change that waited before it. The store then ends on the last change.
//
// It holds no lock, so only one goroutine may use it.
type WriteQueue struct {
	// writes holds the settings with a write in flight, by key.
	writes map[string]*queuedWrite
}

// queuedWrite is the write of a setting in flight, and the change that waits for it.
type queuedWrite struct {
	// next is the value of the change that waits, as gofi config set takes it.
	next []string
	// waiting reports whether a change waits.
	waiting bool
}

// Canonical texts of the boolean settings.
const (
	// TextTrue is a boolean setting that is on.
	TextTrue = "true"
	// TextFalse is a boolean setting that is off.
	TextFalse = "false"
)

// errWrongKind is returned by a typed getter used on a setting of another kind.
var errWrongKind = errors.New("setting has a different type")

// The settings of a database are read and changed as the commands ask, and stored one at a time
// as the Settings view stores them.
var (
	_ Service = (*Settings)(nil)
	_ Setter  = (*Settings)(nil)
)

// New returns settings backed by st and defined by registry.
func New(st *store.Store, registry *Registry) *Settings {
	return &Settings{store: st, registry: registry, now: time.Now, watchers: nil, mu: sync.Mutex{}}
}

// DefaultValues returns every built-in setting at its default, which the Settings view shows
// until the settings are read.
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

// NewWriteQueue returns a queue with no write in flight.
//
// Returns:
//   - *WriteQueue: the queue.
func NewWriteQueue() *WriteQueue {
	return &WriteQueue{writes: map[string]*queuedWrite{}}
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

// Display formats the value for people. Path lists are shown one per line.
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

// Busy reports whether a write of a setting is in flight.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - bool: whether a write is in flight.
func (q *WriteQueue) Busy(key string) bool {
	_, busy := q.writes[key]

	return busy
}

// Done takes in the end of a write of a setting. The change that waited for it goes next, and
// stays in flight. With none waiting, the setting has no write in flight.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - []string: the value of the change that waited, or nil.
//   - bool: whether a change waited, which goes to the store now.
func (q *WriteQueue) Done(key string) ([]string, bool) {
	if queued, busy := q.writes[key]; busy && queued.waiting {
		next := queued.next

		queued.next, queued.waiting = nil, false

		return next, true
	}

	delete(q.writes, key)

	return nil, false
}

// Start begins a write of a setting. With none of its writes in flight, the write goes now.
// Otherwise the change waits for the write in flight, in place of any change that waited before.
//
// Parameters:
//   - key: the setting.
//   - args: the new value, as gofi config set takes it.
//
// Returns:
//   - bool: whether the write goes to the store now.
func (q *WriteQueue) Start(key string, args []string) bool {
	if queued, busy := q.writes[key]; busy {
		queued.next, queued.waiting = slices.Clone(args), true

		return false
	}

	q.writes[key] = &queuedWrite{next: nil, waiting: false}

	return true
}
