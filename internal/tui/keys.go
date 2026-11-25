// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// call turns a controller call into a command that reports its failure as an [ask.CallFailedMsg].
//
// Parameters:
//   - fn: the controller call.
//
// Returns:
//   - tea.Cmd: the command.
func (m *Model) call(fn func(ctx context.Context) error) tea.Cmd {
	return m.run(func(ctx context.Context) tea.Msg {
		err := fn(ctx)
		if err != nil {
			return ask.CallFailedMsg{Err: err}
		}

		return nil
	})
}

// key handles a key press and returns the command it starts, if any.
//
// The open source or sort menu takes every key press. Otherwise ctrl+r refreshes the active source
// from any tab, or the Playlists view's source while that view shows, as the keymap's global keys
// do. The player's transport keys come next. The open list takes the rest, or the Mini player's
// queue where no list shows.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) key(key string) tea.Cmd {
	if cmd, ok := m.view.panel.MenuKey(key); ok {
		return cmd
	}

	switch key {
	case keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit:
		return tea.Quit
	case keymap.Refresh:
		return m.view.panel.RefreshSource()
	default:
		if cmd, ok := m.keys.Key(key, &m.state); ok {
			return cmd
		}
	}

	if layout.Browses(layout.For(m.width, m.height)) {
		return m.view.panel.Browse(key)
	}

	return m.view.upNext.MiniKey(key, &m.state)
}
