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
	marks := &vw.marks
	look := queue.Look{
		Favorite: func(item *playback.Item) bool { return queueFavorite(item, marks) },
		Zones:    &queue.Zones{Repeat: transportZone{key: keymap.Repeat}},
	}

	queue.Draw(cv, area, st, vw.queue, &look, pal)
}

// queueClick hands a click to the Queue view when it hit one of the view's zones.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the Queue view's.
func (m *Model) queueClick(tag any) (tea.Cmd, bool) {
	return m.view.queue.Click(tag, &m.state)
}

// queueDoubleClick hands a double-click to the Queue view when it hit one of the view's zones
// that a double-click plays.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the Queue view opens.
func (m *Model) queueDoubleClick(tag any) (tea.Cmd, bool) {
	return m.view.queue.DoubleClick(tag, &m.state)
}

// queueKey hands a key press to the Queue view while it shows.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the controller command the key starts, or nil.
func (m *Model) queueKey(key string) tea.Cmd {
	cmd, _ := m.view.queue.Key(key, &m.state)

	return cmd
}

// queueScroll hands a step of the wheel to the Queue view when it turned over one of the view's
// rows.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the Queue view scrolls.
func (m *Model) queueScroll(tag any, key string) (tea.Cmd, bool) {
	return m.view.queue.Scroll(tag, key, &m.state)
}
