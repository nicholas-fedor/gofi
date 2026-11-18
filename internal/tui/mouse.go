// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
)

// pointer is the state of the mouse: the zones of the frame on screen, the last click, and the
// drag of the progress bar.
type pointer struct {
	// clock reads the time that double-clicks are timed with.
	clock func() time.Time
	// at is when the last click came.
	at time.Time
	// last is the tag of the zone the last click hit, or nil after a double-click.
	last any
	// zones are the zones of the frame on screen, which the update loop keeps after every
	// message.
	zones canvas.Zones
	// drag is the drag of the progress bar while one is under way.
	drag player.SeekDrag
}

// doubleClick is the longest time between the two clicks of a double-click on one zone.
const doubleClick = 400 * time.Millisecond

// newPointer returns the mouse state of a model that has drawn no frame yet.
//
// Parameters:
//   - clock: reads the time, such as [time.Now].
//
// Returns:
//   - pointer: the state, with no zones and no click.
func newPointer(clock func() time.Time) pointer {
	return pointer{clock: clock, at: time.Time{}, last: nil, zones: nil, drag: player.SeekDrag{}}
}

// frame draws the current frame. While the progress bar is dragged, the bar and the elapsed
// time show the position under the pointer, which the release seeks to.
//
// Returns:
//   - *canvas.Canvas: the frame, with its zones.
func (m *Model) frame() *canvas.Canvas {
	st := m.state
	if m.pointer.drag.On() {
		st.Position = m.pointer.drag.Pos()
	}

	// One canvas serves every frame: the frame it held before has been rendered by now.
	if m.canvas == nil {
		m.canvas = canvas.New(m.width, m.height, m.palette.Base)
	} else {
		m.canvas.Reset(m.width, m.height, m.palette.Base)
	}

	renderOn(m.canvas, &st, &m.view, &m.palette)

	return m.canvas
}

// keepZones keeps what the next messages need of the frame the model now draws. It keeps the
// frame's zones, which the next mouse message is looked up in, and the sixel images it places. It
// keeps the frame too, for View to render. While ui.mouse is off, no mouse message comes and no
// zone is kept. While covers draw otherwise than as sixel, the frame places no image.
func (m *Model) keepZones() {
	sixel := m.view.artwork.Protocol() == graphics.Sixel

	m.pointer.zones = nil
	m.drawn = nil
	m.sixel.Show(nil)

	if !m.opts.Mouse && !sixel {
		return
	}

	cv := m.frame()

	m.drawn = cv

	if m.opts.Mouse {
		m.pointer.zones = cv.Zones()
	}

	if sixel {
		m.sixel.Show(cv.Pictures())
	}
}

// mouseMsg handles the mouse messages. A press of the left button clicks the zone under the
// pointer, and the wheel scrolls it. A press on the progress bar starts a drag that its release
// ends. While ui.mouse is off, every mouse message is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was a mouse message.
func (m *Model) mouseMsg(msg tea.Msg) (tea.Cmd, bool) {
	if _, ok := msg.(tea.MouseMsg); !ok {
		return nil, false
	}

	if !m.opts.Mouse {
		return nil, true
	}

	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		return m.mouseDown(tea.Mouse(msg)), true
	case tea.MouseMotionMsg:
		m.pointer.drag.Move(msg.X, m.state.Duration)

		return nil, true
	case tea.MouseReleaseMsg:
		return m.pointer.drag.End(msg.X, m.state.Duration, m.keys), true
	case tea.MouseWheelMsg:
		return m.mouseWheel(tea.Mouse(msg)), true
	default:
		return nil, true
	}
}

// mouseDown handles a press of a mouse button. Only the left button clicks. An open source, sort or
// add source menu takes every click, and a click outside it closes it. The Sources view's remove
// dialog keeps every click from the zones outside it, as it keeps every key. So do the flow dialogs
// and the first run's Welcome dialog, the one on top. A press on the progress bar starts a drag,
// and a press anywhere ends a drag whose release never came.
//
// Parameters:
//   - at: where the press came and which button it was.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
func (m *Model) mouseDown(at tea.Mouse) tea.Cmd {
	m.pointer.drag = player.SeekDrag{}

	if at.Button != tea.MouseLeft {
		return nil
	}

	zone, _ := m.pointer.zones.At(at.X, at.Y)

	if cmd, ok := m.menuClick(zone.Tag); ok {
		return cmd
	}

	switch {
	case m.view.flowHolds(m.width, m.height) && !m.view.flowTakes(zone.Tag):
		return nil
	default:
		// Nothing open keeps the click from the zone.
	}

	if _, ok := zone.Tag.(player.SeekZone); ok {
		m.pointer.drag.Start(&zone, at.X, m.state.Duration)

		return nil
	}

	return m.clickTag(zone.Tag)
}

// clickTag clicks a zone. A second click on the same zone within 400 ms of the first opens it when
// it opens, and starts the count over. The zones of the views that own their zones take their
// clicks and double-clicks through the views.
//
// Parameters:
//   - tag: the tag of the zone, or nil for a click on no zone.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
func (m *Model) clickTag(tag any) tea.Cmd {
	now := m.pointer.clock()
	again := now.Sub(m.pointer.at) <= doubleClick

	if tag != nil && tag == m.pointer.last && again {
		if cmd, ok := m.doubleClick(tag); ok {
			m.pointer.last = nil

			return cmd
		}
	}

	m.pointer.last, m.pointer.at = tag, now

	if cmd, ok := m.zoneClick(tag); ok {
		return cmd
	}

	cmd, _ := m.viewClick(tag)

	return cmd
}

// viewClick hands a click to the open dialog or the view whose zone it hit, among the dialogs and
// views that own their zones.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is a view's.
func (m *Model) viewClick(tag any) (tea.Cmd, bool) {
	for _, click := range []func(tag any) (tea.Cmd, bool){m.dialogClick, m.themeEditorClick, m.beneathClick} {
		if cmd, ok := click(tag); ok {
			return cmd, true
		}
	}

	for _, part := range m.pointers() {
		if cmd, ok := part.Click(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// doubleClick opens what a double-click hit, when the zone is one a double-click opens: an entry
// of the chrome's up next lists, or a zone of a view that owns its zones.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one a double-click opens.
func (m *Model) doubleClick(tag any) (tea.Cmd, bool) {
	if cmd, ok := m.zoneOpen(tag); ok {
		return cmd, true
	}

	for _, part := range m.pointers() {
		if cmd, ok := part.DoubleClick(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// viewScroll hands a step of the wheel to the view whose zone it turned over, among the views
// that own their zones.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one a view scrolls.
func (m *Model) viewScroll(tag any, key string) (tea.Cmd, bool) {
	for _, part := range m.pointers() {
		if cmd, ok := part.Scroll(tag, key); ok {
			return cmd, true
		}
	}

	return nil, false
}

// mouseWheel handles a step of the wheel over the zone under the pointer. An open menu takes the
// wheel over it and drops it elsewhere. The help overlay, the remove dialog, the flow dialogs and
// the Welcome dialog drop it.
//
// Parameters:
//   - at: where the wheel turned and which way.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
func (m *Model) mouseWheel(at tea.Mouse) tea.Cmd {
	var key string

	switch at.Button {
	case tea.MouseWheelUp:
		key = keymap.Up
	case tea.MouseWheelDown:
		key = keymap.Down
	default:
		return nil
	}

	zone, _ := m.pointer.zones.At(at.X, at.Y)
	dialogHolds := m.view.flowHolds(m.width, m.height)

	if part := m.view.menuPart(); part != nil {
		cmd, _ := part.Scroll(zone.Tag, key)

		return cmd
	}

	if (m.view.menuOpen() && !inMenu(zone.Tag)) || dialogHolds {
		return nil
	}

	if cmd, ok := m.zoneScroll(zone.Tag, key); ok {
		return cmd
	}

	cmd, _ := m.viewScroll(zone.Tag, key)

	return cmd
}

// menuClick hands a click to an open menu. The open tab's part takes every click while it shows
// a menu. A click outside any other menu closes it.
//
// Parameters:
//   - tag: the tag of the zone the click hit, or nil for no zone.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether a menu took the click, which then goes no further.
func (m *Model) menuClick(tag any) (tea.Cmd, bool) {
	if part := m.view.menuPart(); part != nil {
		cmd, _ := part.Click(tag)

		return cmd, true
	}

	if m.view.menuOpen() && !inMenu(tag) {
		m.view.closeMenus()

		return nil, true
	}

	return nil, false
}

// inMenu reports whether a zone belongs to the Add to playlist menu.
//
// Parameters:
//   - tag: the tag of the zone, or nil.
//
// Returns:
//   - bool: true for the menu's box and its entries.
func inMenu(tag any) bool {
	switch tag.(type) {
	case menuItemZone, menuBoxZone:
		return true
	default:
		return false
	}
}
