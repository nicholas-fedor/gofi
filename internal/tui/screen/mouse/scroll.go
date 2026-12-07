// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// barScroller is a view with a list that a scrollbar scrolls, such as the Albums view.
type barScroller interface {
	// ScrollTo shows the window a press or a drag on a scrollbar asks for, and reports whether the
	// scrollbar is the view's.
	ScrollTo(to scrollbar.To) (tea.Cmd, bool)
}

// barPress starts a drag with a press on a scrollbar, at the place the last pointer report gave.
// A press on the thumb grabs it, and a press elsewhere on the track jumps there.
//
// Parameters:
//   - zone: the zone pressed.
//
// Returns:
//   - tea.Cmd: the command the jump starts, or nil.
//   - bool: whether the zone is a scrollbar's.
func (m *Mouse) barPress(zone *canvas.Zone) (tea.Cmd, bool) {
	to, ok := m.bar.Start(zone, m.ptr.y)
	if !ok {
		return nil, false
	}

	return m.scrollTo(to), true
}

// barWheel scrolls the list of a scrollbar the wheel turned over by 3 rows a step.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is a scrollbar's.
func (m *Mouse) barWheel(tag any, key string) (tea.Cmd, bool) {
	bar, ok := tag.(scrollbar.Zone)
	if !ok {
		return nil, false
	}

	return m.scrollTo(scrollbar.To{ID: bar.ID, First: bar.First + paging.WheelStep(key), Visible: bar.Visible}), true
}

// scrollTo hands the window a scrollbar asks for to the view whose list it scrolls, or to the Up
// next panel.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: the command the view starts, or nil.
func (m *Mouse) scrollTo(to scrollbar.To) tea.Cmd {
	for _, part := range m.panel.Pointers() {
		scroller, ok := part.(barScroller)
		if !ok {
			continue
		}

		if cmd, ok := scroller.ScrollTo(to); ok {
			return cmd
		}
	}

	m.upNext.ScrollTo(to, m.state())

	return nil
}
