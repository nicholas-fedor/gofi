// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// runCmds runs a command and each command of a batch. It returns the messages they deliver, leaving
// out nil ones.
func runCmds(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg

		for _, each := range batch {
			msgs = append(msgs, runCmds(each)...)
		}

		return msgs
	}

	if msg == nil {
		return nil
	}

	return []tea.Msg{msg}
}

// settingsDB opens a fresh database with its settings, closed when the test ends.
func settingsDB(t *testing.T) (*store.Store, *settings.Settings) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db, settings.New(db, settings.Builtin())
}

// settingsModel returns a full-layout model with real settings over a fresh database and opts
// applied on top. Its Settings view is open, with the settings read into it.
func settingsModel(t *testing.T, opts func(*modelOptions)) (*Model, *settings.Settings) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	_, cfg := settingsDB(t)

	admin := accounts.NewSourceAdmin()
	options := &modelOptions{
		Listed: nil, Themes: themes, Theme: "gofi", Appearance: theme.ModeDark, Log: zerolog.Nop(),
		Settings: cfg, Mouse: true, Admin: admin,
	}
	options.Hooks.Platform = platform.Features{Integrations: true, Attach: true}

	if opts != nil {
		opts(options)
	}

	m := newModel(t.Context(), nil, options)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.Update(live.StateMsg(designtest.State()))

	for _, msg := range runCmds(m.openSettings()) {
		m.Update(msg)
	}

	return m, cfg
}

// update sends a message to the model and runs what it starts. It sends each message back in turn
// until no more come. The tests that use it start no timer, which would wait.
func update(m *Model, msg tea.Msg) {
	pending := []tea.Msg{msg}

	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		_, cmd := m.Update(next)
		pending = append(pending, runCmds(cmd)...)
	}
}
