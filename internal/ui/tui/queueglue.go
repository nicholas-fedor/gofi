// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
)

// drawQueueTab draws the Queue view's panel, with the favorites the marks know of and the
// toolbar's repeat button acting as the repeat key does.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state whose queue shows.
//   - vw: the TUI state, which holds the view's cursor and the marks.
//   - pal: the styles to draw with.
func drawQueueTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	look := queue.Look{
		Favorite: vw.marks.Queued,
		Zones:    &queue.Zones{Repeat: transportZone{key: keymap.Repeat}},
	}

	queue.Draw(cv, area, st, vw.queue, &look, pal)
}

// queueKey hands a key press to the Queue view while it shows.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the controller command the key starts, or nil.
func (m *Model) queueKey(key string) tea.Cmd {
	cmd, _ := m.view.queue.Key(key)

	return cmd
}
