// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestQuitFilter covers what an attached TUI's quit stops: Q, shift+q and ctrl+c stop gofi
// serve, q stops it only while ui.q says quit, a detach and any other way out stop nothing, and
// a TUI that is gofi itself has nothing to stop. Every message but the quit passes untouched.
func TestQuitFilter(t *testing.T) {
	t.Parallel()

	// tests lists the key the TUI quit on, ui.q, and whether gofi serve stops.
	tests := []struct {
		name, key, closeSet string
		attached, want      bool
	}{
		{name: "Q", key: keymap.QuitGofi, closeSet: "", attached: true, want: true},
		{name: "shift+q", key: keymap.QuitGofiShift, closeSet: "", attached: true, want: true},
		{name: "ctrl+c", key: keymap.Quit, closeSet: "", attached: true, want: true},
		{name: "q closes", key: keymap.Close, closeSet: "", attached: true, want: false},
		{name: "q quits", key: keymap.Close, closeSet: "quit", attached: true, want: true},
		{name: "detach", key: "", closeSet: "", attached: true, want: false},
		{name: "other key", key: "enter", closeSet: "", attached: true, want: false},
		{name: "gofi itself", key: keymap.QuitGofi, closeSet: "", attached: false, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sess, opts := sessionOptions(t, zerolog.Nop())

			if tt.closeSet != "" {
				_, err := sess.Settings.Set(t.Context(), settings.QActionKey, []string{tt.closeSet})
				require.NoError(t, err)
			}

			var stopped atomic.Bool

			if tt.attached {
				opts.Stop = func() { stopped.Store(true) }
			}

			m, err := New(t.Context(), nil, opts)
			require.NoError(t, err)

			m.lastKey = tt.key

			assert.Equal(t, tea.Msg(tea.KeyPressMsg{}), quitFilter(m, tea.KeyPressMsg{}))
			assert.False(t, stopped.Load(), "only the quit decides")

			assert.Equal(t, tea.Msg(tea.QuitMsg{}), quitFilter(m, tea.QuitMsg{}))
			assert.Equal(t, tt.want, stopped.Load())
		})
	}
}

// TestCloseQuitsHeld covers what q does once the TUI runs: ui.q is read as the TUI starts and
// followed after each change of it, so the quit reads no database, and a store that cannot be
// read by then still quits as ui.q said. A change to close takes it back.
func TestCloseQuitsHeld(t *testing.T) {
	t.Parallel()

	sess, opts := sessionOptions(t, zerolog.Nop())

	_, err := sess.Settings.Set(t.Context(), settings.QActionKey, []string{"quit"})
	require.NoError(t, err)

	var stopped atomic.Bool

	opts.Stop = func() { stopped.Store(true) }

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)
	require.NoError(t, sess.Close())

	m.lastKey = keymap.Close
	quitFilter(m, tea.QuitMsg{})
	assert.True(t, stopped.Load(), "ui.q was read as the TUI started")

	stopped.Store(false)
	m.liveMsg(closeActionMsg{quits: false})
	quitFilter(m, tea.QuitMsg{})
	assert.False(t, stopped.Load(), "ui.q changed to close")
}

// TestDetach covers a detachMsg, which quits the TUI as no quit key does.
func TestDetach(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	m.Update(tea.KeyPressMsg{Code: 'Q', Text: "Q"})
	require.Equal(t, keymap.QuitGofi, m.lastKey)

	_, cmd := m.Update(detachMsg{})
	require.NotNil(t, cmd)
	assert.Equal(t, tea.Msg(tea.QuitMsg{}), cmd())
	assert.Empty(t, m.lastKey)
}

// TestEndOnDone covers the end of a program as its context is canceled: a detachMsg first, and
// a kill once the program has not ended after the grace, while a program that ends on its own
// hears nothing.
func TestEndOnDone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		running, end := context.WithCancel(t.Context())

		var sent []tea.Msg

		killed := false
		done := make(chan struct{})

		go func() {
			defer close(done)

			endOnDone(ctx, running, func(msg tea.Msg) { sent = append(sent, msg) }, func() { killed = true })
		}()

		cancel()
		<-done

		assert.Equal(t, []tea.Msg{detachMsg{}}, sent)
		assert.True(t, killed, "a program that does not quit is killed")

		end()
	})

	synctest.Test(t, func(t *testing.T) {
		running, end := context.WithCancel(t.Context())
		end()

		endOnDone(t.Context(), running, func(tea.Msg) { assert.Fail(t, "nothing is sent") },
			func() { assert.Fail(t, "nothing is killed") })
	})
}
