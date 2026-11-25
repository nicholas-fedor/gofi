// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
)

// browsingModel builds an 80x24 model over the browsers, without sending it a window size, so
// nothing is loaded. The first browser is the local files and the others are servers named
// "server 1" on, in order. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *wiredModel: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func browsingModel(t *testing.T, browsers ...*fakeBrowser) (*wiredModel, *mocks.MockControls) {
	t.Helper()

	all := make([]source.Browser, 0, len(browsers))
	for _, browser := range browsers {
		all = append(all, browser)
	}

	return modelOver(t, &modelConfig{}, all...)
}

// drain runs cmd and every command the messages it delivers start, feeding each message to m,
// until no command is left. It unpacks batches, as the program would.
//
// Parameters:
//   - tb: the test or benchmark.
//   - m: the model that receives the messages.
//   - cmd: the first command, or nil.
func drain(tb testing.TB, m *wiredModel, cmd tea.Cmd) {
	tb.Helper()

	queue := []tea.Cmd{cmd}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			_, follow := m.Update(msg)
			queue = append(queue, follow)
		}
	}
}

// pressAndLoad sends a key and runs every command it starts, feeding their messages back to m,
// so the pages the key asks for land.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - key: the key press.
func pressAndLoad(t *testing.T, m *wiredModel, key tea.KeyPressMsg) {
	t.Helper()

	_, cmd := m.Update(key)
	drain(t, m, cmd)
}
