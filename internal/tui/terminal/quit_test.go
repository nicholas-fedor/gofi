// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package terminal_test

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
)

// detachGrace is how long a program has to quit on a detach before it is killed.
const detachGrace = 2 * time.Second

// stopRecorder returns options that hand the TUI a stop of gofi serve, as an attached TUI has,
// and the flag the stop sets.
//
// Returns:
//   - func(*assembly.Options): the change to the options.
//   - *atomic.Bool: set once gofi serve is stopped.
func stopRecorder() (func(*assembly.Options), *atomic.Bool) {
	stopped := new(atomic.Bool)

	return func(opts *assembly.Options) { opts.Stop = func() { stopped.Store(true) } }, stopped
}

// quits reports whether a command delivers a quit, alone or in a batch.
//
// Parameters:
//   - cmd: the command, or nil.
//
// Returns:
//   - bool: whether it quits.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}

	switch msg := cmd().(type) {
	case tea.QuitMsg:
		return true
	case tea.BatchMsg:
		return slices.ContainsFunc(msg, quits)
	default:
		return false
	}
}

// keyPress returns the press of a key.
//
// Parameters:
//   - code: the key's code.
//   - text: the text the key types, or "" for a key that types none.
//   - mod: the modifiers held.
//
// Returns:
//   - tea.KeyPressMsg: the press.
func keyPress(code rune, text string, mod tea.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: text, Mod: mod, ShiftedCode: 0, BaseCode: 0, IsRepeat: false}
}

// TestQuitFilter covers what an attached TUI's quit stops. Q, shift+q and ctrl+c stop gofi serve. q
// stops it only while ui.q says quit. A detach and any other way out stop nothing. A TUI that is
// gofi itself has nothing to stop. Every message but the quit passes untouched.
func TestQuitFilter(t *testing.T) {
	t.Parallel()

	// tests lists the key the TUI quit on with its press, ui.q, and whether gofi serve stops. The
	// detach notes a DetachMsg, which leaves no key.
	tests := []struct {
		note           tea.Msg
		name, key      string
		quits          bool
		attached, want bool
	}{
		{name: "Q", key: keymap.QuitGofi, note: keyPress('Q', "Q", 0), quits: false, attached: true, want: true},
		{
			name: "shift+q", key: keymap.QuitGofiShift, note: keyPress('q', "", tea.ModShift), quits: false,
			attached: true, want: true,
		},
		{name: "ctrl+c", key: keymap.Quit, note: keyPress('c', "", tea.ModCtrl), quits: false, attached: true, want: true},
		{name: "q closes", key: keymap.Close, note: keyPress('q', "q", 0), quits: false, attached: true, want: false},
		{name: "q quits", key: keymap.Close, note: keyPress('q', "q", 0), quits: true, attached: true, want: true},
		{name: "detach", key: "", note: terminal.DetachMsg{}, quits: false, attached: true, want: false},
		{name: "other key", key: "enter", note: keyPress(tea.KeyEnter, "", 0), quits: false, attached: true, want: false},
		{
			name: "gofi itself", key: keymap.QuitGofi, note: keyPress('Q', "Q", 0), quits: false,
			attached: false, want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if key, ok := tt.note.(tea.KeyPressMsg); ok {
				require.Equal(t, tt.key, key.String(), "the press is the key")
			}

			var stopped atomic.Bool

			var stop func()
			if tt.attached {
				stop = func() { stopped.Store(true) }
			}

			quit := terminal.NewQuit(stop, tt.quits)
			quit.Note(tt.note)

			assert.Equal(t, tea.Msg(tea.KeyPressMsg{}), quit.Filter(tea.KeyPressMsg{}))
			assert.False(t, stopped.Load(), "only the quit decides")

			assert.Equal(t, tea.Msg(tea.QuitMsg{}), quit.Filter(tea.QuitMsg{}))
			assert.Equal(t, tt.want, stopped.Load())
		})
	}
}

// TestCloseQuitsHeld covers what q does once the TUI runs.
//
// ui.q is read as the TUI starts and followed after each change of it. The quit itself reads no
// database. A store that cannot be read by then still quits as ui.q said. A change to close takes
// it back.
func TestCloseQuitsHeld(t *testing.T) {
	t.Parallel()

	stop, stopped := stopRecorder()
	r := rig.New(t, &rig.Config{
		Settings: map[string]string{settings.QActionKey: "quit"}, Options: stop, Sources: nil,
	})

	require.NoError(t, r.Session.Close())

	attached := r.Attach(t.Context())
	attached.Type(keymap.Close)
	require.NoError(t, attached.Wait())
	assert.True(t, stopped.Load(), "ui.q was read as the TUI started")

	stopped.Store(false)
	r.Send(live.QuitsMsg{Quits: false})

	attached = r.Attach(t.Context())
	attached.Type(keymap.Close)
	require.NoError(t, attached.Wait())
	assert.False(t, stopped.Load(), "ui.q changed to close")
}

// TestDetach covers a detach, which quits the TUI as no quit key does.
//
// The program quits on it before the kill that follows 2 seconds later. A Q typed on a program of
// its own stops gofi serve, but the Q pressed before the detach stops nothing.
func TestDetach(t *testing.T) {
	t.Parallel()

	stop, stopped := stopRecorder()

	control := rig.New(t, &rig.Config{Settings: nil, Options: stop, Sources: nil})
	typed := control.Attach(t.Context())
	typed.Type(keymap.QuitGofi)
	require.NoError(t, typed.Wait())
	require.True(t, stopped.Load(), "a typed Q stops gofi serve")

	stopped.Store(false)

	r := rig.New(t, &rig.Config{Settings: nil, Options: stop, Sources: nil})

	require.True(t, quits(r.Update(r.Key(keymap.QuitGofi))), "Q quits")

	ctx, detach := context.WithCancel(t.Context())
	start := time.Now()
	attached := r.Attach(ctx)
	detach()
	require.NoError(t, attached.Wait())

	assert.Less(t, time.Since(start), detachGrace, "the detach quits the program before the kill")
	assert.False(t, stopped.Load(), "the detach forgets the Q pressed before it")
}
