// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
)

// watcher is one receiver of [Settings.Changes].
type watcher struct {
	// ch receives a value after each change the watcher asked for.
	ch chan struct{}
	// keys are the settings the watcher follows, or none to follow every setting.
	keys []string
}

// BoolGate is a boolean setting seen as a gate, open while the setting is true. One such setting
// turns an integration on and off.
type BoolGate struct {
	// cfg holds the setting.
	cfg Watcher
	// key is the setting.
	key Key[bool]
}

// Reset restores key to its default. An empty key resets every known setting and keeps keys
// this gofi does not know.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: the setting's key, or empty for every setting.
//
// Returns:
//   - error: [ErrUnknownKey], or the write failure.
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

// Set validates the arguments for the setting and stores the result. A value equal to the
// default is stored as unset.
//
// Parameters:
//   - ctx: bounds the write.
//   - key: the setting's key.
//   - args: the value's arguments.
//
// Returns:
//   - Value: the value as stored.
//   - error: [ErrUnknownKey], [ErrInvalidValue], or the write failure.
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

// SetAll validates the arguments of every key in values and stores the results in one transaction,
// so either every value is stored or none is. A value equal to its default is stored as unset, and
// watchers hear of the change once.
//
// Parameters:
//   - ctx: bounds the write.
//   - values: the arguments of each setting, by key.
//
// Returns:
//   - []string: the keys set, sorted.
//   - error: [ErrUnknownKey] or [ErrInvalidValue] before anything is written, or the write failure.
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

// put stores a setting's text inside the transaction.
//
// Parameters:
//   - ctx: bounds the write.
//   - tx: the transaction to write in.
//   - def: the setting's definition.
//   - text: the canonical text. The default's text deletes the stored value.
//
// Returns:
//   - error: the write failure.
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

// Changes returns a channel that receives a value after each change this Settings makes through
// Set, Reset, or Import.
//
// A running gofi follows it to apply a setting the moment it changes. When keys are passed, the
// channel receives a value only for changes to those settings. Changes made while the receiver is
// busy leave one value in the channel, for which the receiver reads the settings again rather than
// counting changes. The channel is closed once ctx ends.
//
// A failed read of a followed setting starts a wait of 5 seconds. Then the channel receives a value
// too, and the receiver reads the settings again. The wait doubles with each failure that follows,
// up to 5 minutes, and starts over once reads have worked for a while.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//   - keys: the settings to follow, or none to follow every setting.
//
// Returns:
//   - <-chan struct{}: the channel, with room for one value.
func (s *Settings) Changes(ctx context.Context, keys ...string) <-chan struct{} {
	watch := &watcher{ch: make(chan struct{}, 1), keys: slices.Clone(keys)}

	s.mu.Lock()

	s.watchers = append(s.watchers, watch)
	s.mu.Unlock()

	context.AfterFunc(ctx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		s.watchers = slices.DeleteFunc(s.watchers, func(other *watcher) bool { return other == watch })

		close(watch.ch)
	})

	return watch.ch
}

// changed tells each watcher that follows one of keys, without waiting for any of them.
//
// Parameters:
//   - keys: the settings that changed.
func (s *Settings) changed(keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, watch := range s.watchers {
		if !watch.follows(keys) {
			continue
		}

		select {
		case watch.ch <- struct{}{}:
		default:
		}
	}
}

// follows reports whether the watcher hears of a change to any of keys.
//
// Parameters:
//   - keys: the settings that changed.
//
// Returns:
//   - bool: whether the watcher follows every setting or one of keys.
func (w *watcher) follows(keys []string) bool {
	if len(w.keys) == 0 {
		return true
	}

	return slices.ContainsFunc(keys, func(key string) bool { return slices.Contains(w.keys, key) })
}

// NewBoolGate returns the gate of a boolean setting.
//
// Parameters:
//   - cfg: the settings.
//   - key: the setting.
//
// Returns:
//   - BoolGate: the gate.
func NewBoolGate(cfg Watcher, key Key[bool]) BoolGate {
	return BoolGate{cfg: cfg, key: key}
}

// Changes follows the setting's changes.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//
// Returns:
//   - <-chan struct{}: receives a value after each change of the setting, and is closed once ctx
//     ends.
func (g BoolGate) Changes(ctx context.Context) <-chan struct{} {
	return g.cfg.Changes(ctx, g.key.name)
}

// Enabled reads the setting.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - bool: the setting's value.
//   - error: the read failure.
func (g BoolGate) Enabled(ctx context.Context) (bool, error) {
	return Get(ctx, g.cfg, g.key)
}
