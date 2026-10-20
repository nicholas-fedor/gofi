// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// clicker is a zone that a click of the left button acts on. Every zone tag is a comparable
// value, so two clicks on the same thing hit equal tags.
type clicker interface {
	// click acts on a click of the zone.
	//
	// Parameters:
	//   - model: the model the click changes.
	//
	// Returns:
	//   - tea.Cmd: the command the click starts, or nil.
	click(model *Model) tea.Cmd
}

// opener is a zone that a double-click opens or plays, as enter does on what the cursor is on.
type opener interface {
	// open acts on the second click of a double-click, after the first selected the zone.
	//
	// Parameters:
	//   - model: the model the double-click changes.
	//
	// Returns:
	//   - tea.Cmd: the command the double-click starts, or nil.
	open(model *Model) tea.Cmd
}

// scroller is a zone that the wheel scrolls, such as a list's rows.
type scroller interface {
	// scroll moves for one step of the wheel.
	//
	// Parameters:
	//   - model: the model the wheel changes.
	//   - key: keymap.Up for a step up, or keymap.Down for a step down.
	//
	// Returns:
	//   - tea.Cmd: the command the step starts, or nil.
	scroll(model *Model, key string) tea.Cmd
}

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
	drag seekDrag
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
	return pointer{clock: clock, at: time.Time{}, last: nil, zones: nil, drag: seekDrag{}}
}

// frame draws the current frame. While the progress bar is dragged, the bar and the elapsed
// time show the position under the pointer, which the release seeks to.
//
// Returns:
//   - *canvas.Canvas: the frame, with its zones.
func (m *Model) frame() *canvas.Canvas {
	st := m.state
	if m.pointer.drag.on {
		st.Position = m.pointer.drag.pos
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

// keepZones keeps what the next messages need of the frame the model now draws: its zones,
// which the next mouse message is looked up in, and the sixel images it places. It keeps the
// frame too, for View to render. While ui.mouse
// is off, no mouse message comes and no zone is kept, and while covers draw otherwise than as
// sixel, the frame places no image.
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

// mouseMsg handles the mouse messages: a press of the left button clicks the zone under the
// pointer, the wheel scrolls it, and a press on the progress bar starts a drag that its release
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
		m.dragSeek(tea.Mouse(msg))

		return nil, true
	case tea.MouseReleaseMsg:
		return m.endSeek(tea.Mouse(msg)), true
	case tea.MouseWheelMsg:
		return m.mouseWheel(tea.Mouse(msg)), true
	default:
		return nil, true
	}
}

// mouseDown handles a press of a mouse button. Only the left button clicks. An open source, sort
// or add source menu takes every click, and a click outside it closes it. The Sources view's remove dialog
// keeps every click from the zones outside it, as it keeps every key, and so do the flow dialogs
// and the first run's Welcome dialog, the one on top. A press on the progress bar starts a drag,
// and a press anywhere ends a drag whose release never came.
//
// Parameters:
//   - at: where the press came and which button it was.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
func (m *Model) mouseDown(at tea.Mouse) tea.Cmd {
	m.pointer.drag = seekDrag{}

	if at.Button != tea.MouseLeft {
		return nil
	}

	zone, _ := m.pointer.zones.At(at.X, at.Y)

	switch {
	case m.view.menuOpen() && !inMenu(zone.Tag):
		m.view.closeMenus()

		return nil
	case m.view.sources.Removing() && !sourcesview.Holds(zone.Tag):
		return nil
	case m.view.flowHolds(m.width, m.height) && !m.view.flowTakes(zone.Tag):
		return nil
	default:
		// Nothing open keeps the click from the zone.
	}

	if _, ok := zone.Tag.(seekZone); ok {
		m.startSeek(&zone, at.X)

		return nil
	}

	return m.clickTag(zone.Tag)
}

// clickTag clicks a zone. A second click on the same zone within doubleClick of the first opens
// it when it opens, and starts the count over. The zones of the views that own their zones take
// their clicks and double-clicks through the views.
//
// Parameters:
//   - tag: the tag of the zone, or nil for a click on no zone.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
func (m *Model) clickTag(tag any) tea.Cmd {
	now := m.pointer.clock()
	again := now.Sub(m.pointer.at) <= doubleClick

	if op, ok := tag.(opener); ok && tag == m.pointer.last && again {
		m.pointer.last = nil

		return op.open(m)
	}

	if _, root := tag.(clicker); !root && tag != nil && tag == m.pointer.last && again {
		if cmd, ok := m.viewDoubleClick(tag); ok {
			m.pointer.last = nil

			return cmd
		}
	}

	m.pointer.last, m.pointer.at = tag, now

	if cl, ok := tag.(clicker); ok {
		return cl.click(m)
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
	clicks := []func(tag any) (tea.Cmd, bool){
		m.dialogClick, m.themeEditorClick, m.welcomeClick, m.searchClick, m.queueClick, m.artistsClick, m.tracksClick,
		m.radioClick, m.browseClick, m.sourcesClick, m.settingsClick, m.albumsClick, m.albumDetailClick,
		m.playlistsClick,
	}

	for _, click := range clicks {
		if cmd, ok := click(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// viewDoubleClick hands a double-click to the view whose zone it hit, among the views that own
// their zones, when the zone is one a double-click opens.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one a view opens.
func (m *Model) viewDoubleClick(tag any) (tea.Cmd, bool) {
	opens := []func(tag any) (tea.Cmd, bool){
		m.searchDoubleClick, m.queueDoubleClick, m.artistsDoubleClick, m.tracksDoubleClick, m.radioDoubleClick,
		m.browseDoubleClick, m.sourcesDoubleClick, m.settingsDoubleClick, m.albumsDoubleClick, m.albumDetailDoubleClick,
		m.playlistsDoubleClick,
	}

	for _, open := range opens {
		if cmd, ok := open(tag); ok {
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
	scrolls := []func(tag any, key string) (tea.Cmd, bool){
		m.searchScroll, m.queueScroll, m.artistsScroll, m.tracksScroll, m.radioScroll, m.browseScroll,
		m.sourcesScroll, m.settingsScroll, m.albumsScroll, m.albumDetailScroll, m.playlistsScroll,
	}

	for _, scroll := range scrolls {
		if cmd, ok := scroll(tag, key); ok {
			return cmd, true
		}
	}

	return nil, false
}

// mouseWheel handles a step of the wheel over the zone under the pointer. An open menu takes the
// wheel over it and drops it elsewhere, and the help overlay, the remove dialog, the flow dialogs
// and the Welcome dialog drop it.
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
	dialogHolds := m.view.sources.Removing() || m.view.flowHolds(m.width, m.height)

	if (m.view.menuOpen() && !inMenu(zone.Tag)) || dialogHolds {
		return nil
	}

	if sc, ok := zone.Tag.(scroller); ok {
		return sc.scroll(m, key)
	}

	cmd, _ := m.viewScroll(zone.Tag, key)

	return cmd
}

// inMenu reports whether a zone belongs to the open source, sort or add source menu.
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
