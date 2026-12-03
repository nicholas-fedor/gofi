// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// Deps is what a [Mouse] acts on and reads outside itself.
type Deps struct {
	// Clock reads the time that double-clicks are timed with, such as [time.Now].
	Clock func() time.Time
	// State returns the latest playback snapshot, which the progress bar and the volume act on.
	State func() *playback.State
	// Size returns the window's width and height in cells.
	Size func() (int, int)
	// Key handles a global or playback key, as a click on a player control does what its key does.
	Key func(key string) tea.Cmd
	// Focus gives the focus to the panel a press hit, at its column and row, and puts the panel's
	// cursor on the zone pressed, as the TUI's focus decides.
	Focus func(col, row int, hit any)
	// Panel is the main panel, with its menus, its views and what covers them.
	Panel *panel.Panel
	// Keys are the player's transport keys, which the volume and the progress bar act through.
	Keys *transport.Keys
	// UpNext is the Up next panel and the Mini player's queue.
	UpNext *upnext.Panel
	// Dialogs holds the dialogs, which keep the clicks from the zones outside them.
	Dialogs *dialog.Host
	// Toasts is the stack of toasts a click dismisses.
	Toasts *toast.Stack
	// Help is the state of the help overlay, which the help hint opens and a click on it closes.
	Help *help.State
	// On reports whether gofi takes the mouse, as ui.mouse says. Off, every mouse message is
	// dropped.
	On bool
}

// Mouse is the state of the mouse: the zones of the frame on screen, the last click, and the drag
// of the progress bar. It maps each mouse message to what the zone under the pointer does.
type Mouse struct {
	// at is when the last click came.
	at time.Time
	// last is the tag of the zone the last click hit, or nil after a double-click.
	last any
	// clock reads the time that double-clicks are timed with.
	clock func() time.Time
	// state returns the latest playback snapshot.
	state func() *playback.State
	// size returns the window's width and height in cells.
	size func() (int, int)
	// key handles a global or playback key.
	key func(key string) tea.Cmd
	// focus gives the focus to the panel a press hit.
	focus func(col, row int, hit any)
	// panel is the main panel.
	panel *panel.Panel
	// keys are the player's transport keys.
	keys *transport.Keys
	// upNext is the Up next panel and the Mini player's queue.
	upNext *upnext.Panel
	// dialogs holds the dialogs.
	dialogs *dialog.Host
	// toasts is the stack of toasts.
	toasts *toast.Stack
	// help is the state of the help overlay.
	help *help.State
	// zones are the zones of the frame on screen, which the update loop keeps after every
	// message.
	zones canvas.Zones
	// drag is the drag of the progress bar while one is under way.
	drag player.SeekDrag
	// on reports whether gofi takes the mouse, as ui.mouse says.
	on bool
}

// doubleClick is the longest time between the two clicks of a double-click on one zone.
const doubleClick = 400 * time.Millisecond

// New returns the mouse of a TUI that has drawn no frame yet.
//
// Parameters:
//   - deps: the clock, the setting and what the mouse acts on.
//
// Returns:
//   - *Mouse: the mouse, with no zones and no click.
func New(deps *Deps) *Mouse {
	return &Mouse{
		at: time.Time{}, last: nil, clock: deps.Clock, state: deps.State, size: deps.Size, key: deps.Key,
		focus: deps.Focus, panel: deps.Panel, keys: deps.Keys, upNext: deps.UpNext, dialogs: deps.Dialogs,
		toasts: deps.Toasts, help: deps.Help, zones: nil, drag: player.SeekDrag{}, on: deps.On,
	}
}

// Dragged returns the position under the pointer while the progress bar is dragged, which the bar
// and the elapsed time show and the release seeks to.
//
// Returns:
//   - [time.Duration]: the position.
//   - bool: whether a drag is under way.
func (m *Mouse) Dragged() (time.Duration, bool) {
	if !m.drag.On() {
		return 0, false
	}

	return m.drag.Pos(), true
}

// Keep keeps the zones of the frame on screen, which the next mouse message is looked up in.
//
// Parameters:
//   - zones: the zones, or nil while no frame keeps any.
func (m *Mouse) Keep(zones canvas.Zones) {
	m.zones = zones
}

// Msg handles the mouse messages. A press of the left button clicks the zone under the pointer,
// and the wheel scrolls it. A press on the progress bar starts a drag that its release ends. While
// ui.mouse is off, every mouse message is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was a mouse message.
func (m *Mouse) Msg(msg tea.Msg) (tea.Cmd, bool) {
	if _, ok := msg.(tea.MouseMsg); !ok {
		return nil, false
	}

	if !m.on {
		return nil, true
	}

	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		return m.mouseDown(tea.Mouse(msg)), true
	case tea.MouseMotionMsg:
		m.drag.Move(msg.X, m.state().Duration)

		return nil, true
	case tea.MouseReleaseMsg:
		return m.drag.End(msg.X, m.state().Duration, m.keys), true
	case tea.MouseWheelMsg:
		return m.mouseWheel(tea.Mouse(msg)), true
	default:
		return nil, true
	}
}

// On reports whether gofi takes the mouse, as ui.mouse says. Off, the terminal keeps the mouse for
// its own selection, no zone is kept, and every mouse message is dropped.
//
// Returns:
//   - bool: whether gofi takes the mouse.
func (m *Mouse) On() bool {
	return m.on
}

// Reset forgets the zones, the last click and the drag, as for a TUI that opens on another
// terminal.
func (m *Mouse) Reset() {
	m.at, m.last, m.zones, m.drag = time.Time{}, nil, nil, player.SeekDrag{}
}

// clickTag clicks a zone. A second click on the same zone within 400 ms of the first opens it when
// it opens, and starts the count over. A second click on a zone that toggles does nothing, so a
// double-click on it acts once. The zones of the views that own their zones take their clicks and
// double-clicks through the views.
//
// Parameters:
//   - tag: the tag of the zone, or nil for a click on no zone.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
func (m *Mouse) clickTag(tag any) tea.Cmd {
	now := m.clock()
	again := now.Sub(m.at) <= doubleClick

	if tag != nil && tag == m.last && again {
		if cmd, ok := m.doubleClick(tag); ok {
			m.last = nil

			return cmd
		}

		if toggles(tag) {
			m.last = nil

			return nil
		}
	}

	m.last, m.at = tag, now

	if cmd, ok := m.ZoneClick(tag); ok {
		return cmd
	}

	cmd, _ := m.viewClick(tag)

	return cmd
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
func (m *Mouse) doubleClick(tag any) (tea.Cmd, bool) {
	if cmd, ok := m.zoneOpen(tag); ok {
		return cmd, true
	}

	for _, part := range m.panel.Pointers() {
		if cmd, ok := part.DoubleClick(tag); ok {
			return cmd, true
		}
	}

	return nil, false
}

// mouseDown handles a press of a mouse button. The left button clicks, and the right one opens a
// context menu. An open source, sort or
// add source menu takes every click, and a click outside it closes it. The Sources view's remove
// dialog keeps every click from the zones outside it, as it keeps every key. So do the flow dialogs
// and the first run's Welcome dialog, the one on top. A toast shows over them all and takes a click
// on it. A press no menu, dialog or toast takes gives the focus to the panel it hits. A press on the
// progress bar starts a drag, and a press anywhere ends a drag whose release never came.
//
// Parameters:
//   - at: where the press came and which button it was.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
func (m *Mouse) mouseDown(at tea.Mouse) tea.Cmd {
	m.drag = player.SeekDrag{}

	if at.Button == tea.MouseRight {
		return m.rightClick(at)
	}

	if at.Button != tea.MouseLeft {
		return nil
	}

	zone, _ := m.zones.At(at.X, at.Y)

	if cmd, ok := m.panel.MenuClick(zone.Tag); ok {
		return cmd
	}

	width, height := m.size()
	_, onToast := zone.Tag.(toast.Zone)

	switch {
	case onToast:
		// The toasts show over the dialogs, so a click on one reaches it.
	case m.dialogs.Holds(width, height) && !m.dialogs.Takes(zone.Tag):
		return nil
	case m.dialogs.Holds(width, height):
		// The dialog's own control takes the click, and the panels under it keep the focus.
	default:
		m.focus(at.X, at.Y, zone.Tag)
	}

	if _, ok := zone.Tag.(player.SeekZone); ok {
		m.drag.Start(&zone, at.X, m.state().Duration)

		return nil
	}

	return m.clickTag(zone.Tag)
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
func (m *Mouse) mouseWheel(at tea.Mouse) tea.Cmd {
	var key string

	switch at.Button {
	case tea.MouseWheelUp:
		key = keymap.Up
	case tea.MouseWheelDown:
		key = keymap.Down
	default:
		return nil
	}

	zone, _ := m.zones.At(at.X, at.Y)
	dialogHolds := m.dialogs.Holds(m.size())

	if cmd, ok := m.panel.MenuScroll(zone.Tag, key); ok {
		return cmd
	}

	if dialogHolds {
		return nil
	}

	if cmd, ok := m.zoneScroll(zone.Tag, key); ok {
		return cmd
	}

	cmd, _ := m.viewScroll(zone.Tag, key)

	return cmd
}

// rightClick opens the context menu of the zone a right click hit, at the pointer: an Up next
// entry's, or a row's of the view the main panel shows. It closes the Add to playlist menu or a
// context menu already open first. While a view's menu, the help overlay or a
// dialog is open, a right click does nothing. It gives the focus to the panel it hits, as a click
// does.
//
// Parameters:
//   - at: where the press came.
//
// Returns:
//   - tea.Cmd: what moving the cursor to the row started, or nil.
func (m *Mouse) rightClick(at tea.Mouse) tea.Cmd {
	width, height := m.size()
	if m.help.Open || m.dialogs.Holds(width, height) || m.panel.Cover().Menu() != nil {
		return nil
	}

	zone, _ := m.zones.At(at.X, at.Y)

	m.panel.CloseMenus()
	m.focus(at.X, at.Y, zone.Tag)

	if m.zoneContext(zone.Tag, at.X, at.Y) {
		return nil
	}

	return m.panel.ContextClick(zone.Tag, at.X, at.Y)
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
func (m *Mouse) viewClick(tag any) (tea.Cmd, bool) {
	if cmd, ok := m.dialogs.Click(tag); ok {
		return cmd, true
	}

	for _, part := range m.panel.Pointers() {
		if cmd, ok := part.Click(tag); ok {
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
func (m *Mouse) viewScroll(tag any, key string) (tea.Cmd, bool) {
	for _, part := range m.panel.Pointers() {
		if cmd, ok := part.Scroll(tag, key); ok {
			return cmd, true
		}
	}

	return nil, false
}
