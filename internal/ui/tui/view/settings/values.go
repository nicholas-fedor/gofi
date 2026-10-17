// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// settingValues holds the value of every setting the sections show, by key.
type settingValues map[string]settings.Value

// queuedWrite is the write of a setting in flight, and the change that waits for it, so the
// writes of one setting reach the store one at a time and in the order they were made.
type queuedWrite struct {
	// next is the value of the change that waits, as gofi config set takes it.
	next []string
	// waiting reports whether a change waits.
	waiting bool
}

// Canonical texts of the boolean settings.
const (
	// textTrue is a boolean setting that is on.
	textTrue = "true"
	// textFalse is a boolean setting that is off.
	textFalse = "false"
)

// Settings the sections show that the rest of gofi reads too.
const (
	// libraryPathsKey is the music folders.
	libraryPathsKey = "library.paths"
	// searchLocalKey is whether a search of every source asks the music folders.
	searchLocalKey = "search.local"
	// coverArtKey is how covers draw.
	coverArtKey = "ui.cover_art"
	// secretsBackendKey is where credentials are kept.
	secretsBackendKey = "secrets.backend"
)

// defaultValues returns every built-in setting at its default, which the sections show until
// the settings are read.
//
// Returns:
//   - settingValues: the defaults, by key.
func defaultValues() settingValues {
	defs := settings.Builtin().Defs()
	values := make(settingValues, len(defs))

	for _, def := range defs {
		values[def.Key] = settings.Value{Text: def.Default, Def: def, Default: true}
	}

	return values
}

// Load reads the settings the sections show, outside the update loop. A view without a
// lister shows the defaults.
//
// Returns:
//   - tea.Cmd: the read, which delivers a [ReadMsg], or nil.
func (s *State) Load() tea.Cmd {
	lister := s.deps.Lister
	if lister == nil {
		return nil
	}

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		values, err := lister.List(ctx)
		if err != nil {
			err = fmt.Errorf("read settings: %w", err)
		}

		return ReadMsg{Err: err, values: values}
	})
}

// Write stores a setting the view changed and shows the new text at once. The writes of one
// setting go to the store one at a time: a change made while one is in flight waits for it, in
// place of any change that waited before it, so the store ends on the last change. A view
// without a store changes the setting it shows alone.
//
// Parameters:
//   - key: the setting.
//   - args: the new value, as gofi config set takes it.
//
// Returns:
//   - tea.Cmd: the write, which delivers a [WrittenMsg], or nil while one is in flight or
//     there is no store.
func (s *State) Write(key string, args ...string) tea.Cmd {
	value := s.values[key]

	text, err := value.Def.Parse(args)
	if err == nil {
		value.Text, value.Default = text, false
		s.values[key] = value
	}

	if s.deps.Store == nil {
		return nil
	}

	if queued, busy := s.writes[key]; busy {
		queued.next, queued.waiting = slices.Clone(args), true

		return nil
	}

	s.writes[key] = &queuedWrite{next: nil, waiting: false}

	return s.send(key, args)
}

// bounds returns the range a number setting must lie in.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - lo: the least value, or 0 when the setting names no range.
//   - hi: the greatest value, or 0 when the setting names no range.
//
//nolint:nonamedreturns // Same-type returns need names.
func (v settingValues) bounds(key string) (lo, hi float64) {
	if limits := v[key].Def.Bounds; limits != nil {
		return limits.Min, limits.Max
	}

	return 0, 0
}

// folders returns the music folders, the value of library.paths.
//
// Returns:
//   - []string: the folders, or nil when the setting holds none.
func (v settingValues) folders() []string {
	value := v[libraryPathsKey]

	decoded, err := value.Def.Decode(value.Text)
	if err != nil {
		return nil
	}

	paths, ok := decoded.([]string)
	if !ok {
		return nil
	}

	return paths
}

// number returns the value of a number setting.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - float64: the value, or 0 when it is not a number.
func (v settingValues) number(key string) float64 {
	number, err := strconv.ParseFloat(v[key].Text, 64)
	if err != nil {
		return 0
	}

	return number
}

// on returns the value of a boolean setting.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - bool: whether the setting is on.
func (v settingValues) on(key string) bool {
	return v[key].Text == textTrue
}

// text returns the canonical text of a setting.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - string: the text, or "" for a setting the view does not know.
func (v settingValues) text(key string) string {
	return v[key].Text
}

// landValues takes in the settings as they were read. A failed read keeps the values the view
// shows, and so does a setting with a write in flight, which shows the change it writes.
//
// Parameters:
//   - msg: the settings.
func (s *State) landValues(msg *ReadMsg) {
	if msg.Err != nil {
		return
	}

	for _, value := range msg.values {
		if _, busy := s.writes[value.Def.Key]; !busy {
			s.values[value.Def.Key] = value
		}
	}
}

// landWritten takes in the outcome of a write: the change that waited for it goes to the store
// next, and with none waiting, the view shows the setting as it was stored, when the store
// said, or, after a failed write, reads what the settings hold.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the write of the change that waited, the read after a failed write, or nil.
func (s *State) landWritten(msg *WrittenMsg) tea.Cmd {
	if queued, busy := s.writes[msg.key]; busy && queued.waiting {
		next := queued.next

		queued.next, queued.waiting = nil, false

		return s.send(msg.key, next)
	}

	delete(s.writes, msg.key)

	if msg.Err != nil {
		return s.Load()
	}

	if msg.value.Def.Key == msg.key {
		s.values[msg.key] = msg.value
	}

	return nil
}

// send writes a setting to the store, outside the update loop.
//
// Parameters:
//   - key: the setting.
//   - args: the new value, as gofi config set takes it.
//
// Returns:
//   - tea.Cmd: the write, which delivers a [WrittenMsg].
func (s *State) send(key string, args []string) tea.Cmd {
	store := s.deps.Store

	return s.deps.Run(func(ctx context.Context) tea.Msg {
		stored, err := store.Set(ctx, key, args)
		if err != nil {
			err = fmt.Errorf("set %s: %w", key, err)
		}

		return WrittenMsg{Err: err, key: key, value: stored}
	})
}
