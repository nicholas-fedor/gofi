// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// Open reads the settings the sections show, outside the update loop, as the view opens and again
// once a change made outside it lands. A view without a lister shows the defaults.
//
// Returns:
//   - tea.Cmd: the read, which delivers a [ReadMsg], or nil.
func (s *State) Open() tea.Cmd {
	lister := s.deps.Lister
	if lister == nil {
		return nil
	}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		values, err := lister.List(ctx)
		if err != nil {
			err = fmt.Errorf("read settings: %w", err)
		}

		return ReadMsg{Err: err, values: values}
	})
}

// write stores a setting the view changed and shows the new text at once. The writes of one
// setting go to the store one at a time. A change made while one is in flight waits for it, in
// place of any change that waited before it. So the store ends on the last change. A view
// without a store changes the setting it shows alone.
//
// Parameters:
//   - key: the setting.
//   - args: the new value, as gofi config set takes it.
//
// Returns:
//   - tea.Cmd: the write, which delivers a [WrittenMsg], or nil while one is in flight or
//     there is no store.
func (s *State) write(key string, args ...string) tea.Cmd {
	value := s.values[key]

	text, err := value.Def.Parse(args)
	if err == nil {
		value.Text, value.Default = text, false
		s.values[key] = value
	}

	if s.deps.Store == nil {
		return nil
	}

	if !s.writes.Start(key, args) {
		return nil
	}

	return s.send(key, args)
}

// landValues takes in the settings as they were read. A failed read keeps the values the view
// shows. So does a setting with a write in flight, which shows the change it writes.
//
// Parameters:
//   - msg: the settings.
func (s *State) landValues(msg *ReadMsg) {
	if msg.Err != nil {
		return
	}

	for _, value := range msg.values {
		if !s.writes.Busy(value.Def.Key) {
			s.values[value.Def.Key] = value
		}
	}
}

// landWritten takes in the outcome of a write. The change that waited for it goes to the store
// next. With none waiting, the view shows the setting as it was stored, when the store said.
// After a failed write, it reads what the settings hold instead.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the write of the change that waited, the read after a failed write, or nil.
func (s *State) landWritten(msg *WrittenMsg) tea.Cmd {
	if next, waited := s.writes.Done(msg.key); waited {
		return s.send(msg.key, next)
	}

	if msg.Err != nil {
		return s.Open()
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

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		stored, err := store.Set(ctx, key, args)
		if err != nil {
			err = fmt.Errorf("set %s: %w", key, err)
		}

		return WrittenMsg{Err: err, key: key, value: stored}
	})
}
