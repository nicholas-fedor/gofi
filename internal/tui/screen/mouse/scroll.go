// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	"time"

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

// barMoveMsg is the window a dragged scrollbar shows after the pointer moved.
type barMoveMsg struct {
	// to is the window.
	to scrollbar.To
}

// barRestMsg checks whether the thumb of a dragged scrollbar has rested long enough for its list
// to load the window under it.
type barRestMsg struct{}

// barRest is how long the thumb of a dragged scrollbar rests before its list loads the window
// under it: as long as a pause in a drag lasts, so a fast drag asks for none of the rows it passes.
const barRest = 120 * time.Millisecond

// Scrolling reports whether a drag moves a scrollbar's thumb while its list waits to load the
// window under it. What the rows show, such as covers and favorites, waits as well.
//
// Returns:
//   - bool: whether it does.
func (m *Mouse) Scrolling() bool {
	return !m.barMoved.IsZero()
}

// barLoad loads the window under the thumb of a dragged scrollbar that moved since its list last
// loaded, as when the thumb rests or the button is released.
//
// Returns:
//   - tea.Cmd: the list's loads, or nil when the thumb has not moved.
func (m *Mouse) barLoad() tea.Cmd {
	if m.barMoved.IsZero() {
		return nil
	}

	m.barMoved = time.Time{}

	return m.scrollTo(m.bar.Rest())
}

// barMsg takes the moves of a dragged scrollbar and the checks of whether its thumb rests.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the list's loads, or the next check, or nil.
//   - bool: whether the message was one of them.
func (m *Mouse) barMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case barMoveMsg:
		return m.barMove(msg.to), true
	case barRestMsg:
		m.barWaits = false

		return m.barRested(), true
	default:
		return nil, false
	}
}

// barMove shows the window a drag of a scrollbar moved to, without loading it, and checks 120 ms
// later whether the thumb has rested. One check waits at a time.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - tea.Cmd: the check, or nil while one waits.
func (m *Mouse) barMove(to scrollbar.To) tea.Cmd {
	m.barMoved = m.clock()

	shown := m.scrollTo(to)

	if m.barWaits {
		return shown
	}

	m.barWaits = true

	return tea.Batch(shown, tea.Tick(barRest, func(time.Time) tea.Msg { return barRestMsg{} }))
}

// barRested loads the window under a dragged scrollbar's thumb once the thumb has rested 120 ms,
// or checks again once it could have.
//
// Returns:
//   - tea.Cmd: the list's loads, the next check, or nil.
func (m *Mouse) barRested() tea.Cmd {
	if m.barMoved.IsZero() {
		return nil
	}

	if wait := barRest - m.clock().Sub(m.barMoved); wait > 0 {
		m.barWaits = true

		return tea.Tick(wait, func(time.Time) tea.Msg { return barRestMsg{} })
	}

	return m.barLoad()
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

	to := scrollbar.To{ID: bar.ID, First: bar.First + paging.WheelStep(key), Visible: bar.Visible, Moving: false}

	return m.scrollTo(to), true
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
