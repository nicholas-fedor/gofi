// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
	"maps"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/desktop"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/scrobbling"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// readMsg delivers the settings the sections show, read as the view opens and after each change
// of the settings. The caller logs Err whether the view still shows or not.
type readMsg struct {
	// Err is why the settings could not be read, or nil.
	Err error
	// values are the settings, in registry order.
	values []settings.Value
}

// writtenMsg delivers the outcome of a change a section made. The caller logs Err whether the
// view still shows or not.
type writtenMsg struct {
	// Err is the failed write, or nil.
	Err error
	// key is the setting.
	key string
	// value is the setting as it was stored.
	value settings.Value
}

// Noted logs the failure in a message of the Settings view, whether the view still shows or not.
//
// The caller then hands the message to the view while it shows.
//
// Parameters:
//   - msg: the message.
//   - log: where the failures go.
//
// Returns:
//   - bool: whether the message is one of the view's own.
func Noted(msg tea.Msg, log *zerolog.Logger) bool {
	var (
		err  error
		what string
	)

	switch msg := msg.(type) {
	case readMsg:
		err, what = msg.Err, "could not read the settings"
	case writtenMsg:
		err, what = msg.Err, "could not change the setting"
	case scrobbling.LinksMsg:
		err, what = msg.Err, "could not read the scrobble links"
	case desktop.CheckMsg, desktop.TerminalsMsg:
		// The messages of the check and the terminals have no failure of their own.
	default:
		return false
	}

	if err != nil {
		log.Warn().Err(err).Msg(what)
	}

	return true
}

// Update takes in the outcome of one of the view's calls.
//
// The calls read the settings, change one, read how the scrobbling services are linked and run
// the desktop check. A change of the links made elsewhere reads them again. Update also takes text
// pasted while a text setting is edited in its field. It takes each playback snapshot, whose audio
// output the Output row names once an output reports one. A failed read keeps what the view shows.
// After a failed change, Update reads the settings again and the view shows what is stored.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the write of a change that waited, the read after a failed change, or nil.
//   - bool: whether the message was the view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		return nil, s.paste(msg.Content)
	case view.PlaybackMsg:
		s.playback.SetOutput(msg.State.Output)

		return nil, true
	default:
		return s.land(msg)
	}
}

// land takes in the outcome of one of the view's calls, as Update describes.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read a failed change starts, or nil.
//   - bool: whether the message was such an outcome.
func (s *State) land(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case readMsg:
		s.landValues(&msg)

		return nil, true
	case writtenMsg:
		return s.landWritten(&msg), true
	default:
		if cmd, ok := s.scrobbling.Update(msg); ok {
			return cmd, true
		}

		if cmd, ok := s.appearance.Update(msg); ok {
			return cmd, true
		}

		return s.desktop.Update(msg)
	}
}

// Values returns the settings the sections show, by key.
//
// Returns:
//   - settings.Values: a copy of the settings.
func (s *State) Values() settings.Values {
	return maps.Clone(s.values)
}

// Open reads the settings the sections show, outside the update loop, as the view opens and again
// after a change made outside it. A view without a lister shows the defaults.
//
// Returns:
//   - tea.Cmd: the read, which delivers the settings read, or nil.
func (s *State) Open() tea.Cmd {
	lister := s.lister
	if lister == nil {
		return nil
	}

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		values, err := lister.List(ctx)
		if err != nil {
			err = fmt.Errorf("read settings: %w", err)
		}

		return readMsg{Err: err, values: values}
	})
}

// Write stores a setting the view changed and shows the new text at once.
//
// The writes of one setting go to the store one at a time. A change made while one is in flight
// waits for it, in place of any change that waited before it. The last change made is then the
// last one written. A view without a store changes the setting it shows alone.
//
// Parameters:
//   - key: the setting.
//   - args: the new value, as gofi config set takes it.
//
// Returns:
//   - tea.Cmd: the write, which delivers its outcome, or nil while one is in flight or
//     there is no store.
func (s *State) Write(key string, args ...string) tea.Cmd {
	value := s.values[key]

	text, err := value.Def.Parse(args)
	if err == nil {
		value.Text, value.Default = text, false
		s.values[key] = value
	}

	if s.store == nil {
		return nil
	}

	if !s.writes.Start(key, args) {
		return nil
	}

	return s.send(key, args)
}

// landValues takes in the settings as they were read. A failed read keeps the values the view
// shows. A setting with a write in flight keeps its value too, which is the change it writes.
//
// Parameters:
//   - msg: the settings.
func (s *State) landValues(msg *readMsg) {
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
// After a failed write, it reads the stored settings instead.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the write of the change that waited, the read after a failed write, or nil.
func (s *State) landWritten(msg *writtenMsg) tea.Cmd {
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
//   - tea.Cmd: the write, which delivers its outcome.
func (s *State) send(key string, args []string) tea.Cmd {
	store := s.store

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		stored, err := store.Set(ctx, key, args)
		if err != nil {
			err = fmt.Errorf("set %s: %w", key, err)
		}

		return writtenMsg{Err: err, key: key, value: stored}
	})
}
