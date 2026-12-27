// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mouse

import (
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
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
	// Key handles a global or playback key.
	Key func(key string) tea.Cmd
	// Focus gives the focus to the panel a press hit, at its column and row, and puts the panel's
	// cursor on the zone pressed.
	Focus func(col, row int, hit any)
	// Panel is the main panel, with its menus, its views, and what covers them.
	Panel *panel.Panel
	// Keys are the player's transport keys, which the volume and the progress bar act through.
	Keys *transport.Keys
	// UpNext is the Up next panel and the Mini player's queue.
	UpNext *upnext.Panel
	// Dialogs holds the dialogs, which keep the clicks from the zones outside them.
	Dialogs *dialog.Host
	// Toasts is the stack of toasts a click dismisses.
	Toasts *toast.Stack
	// Help is the state of the help overlay, which the help hint opens and a click on it.
	Help *help.State
	// End is what the time at the end of the players' progress shows, which a click on it turns.
	End *transport.EndTime
	// On reports whether gofi takes the mouse, without which every mouse message is dropped.
	On bool
}

// Mouse is the state of the mouse, with the zones of the frame on screen, the last click, and the
// drag of the progress bar. It maps each mouse message to what the zone under the pointer does.
type Mouse struct {
	// at is when the last click came.
	at time.Time
	// barMoved is when a drag last moved a scrollbar's thumb, or zero once its list has loaded the
	// window under it.
	barMoved time.Time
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
	// dialogs hosts the dialogs, which keep the clicks from the zones outside them.
	dialogs *dialog.Host
	// toasts is the stack of toasts.
	toasts *toast.Stack
	// help is the state of the help overlay.
	help *help.State
	// end is what the time at the end of the players' progress shows.
	end *transport.EndTime
	// zones are the zones of the frame on screen, which the update loop keeps after every message.
	zones canvas.Zones
	// cuts are the cut texts of the frame on screen, which the update loop keeps with the zones.
	cuts canvas.Cuts
	// bar is the drag of a scrollbar while one is under way.
	bar scrollbar.Drag
	// ptr is how the terminal reports the pointer, in cells or in pixels.
	ptr pointer
	// drag is the drag of the progress bar while one is under way.
	drag player.SeekDrag
	// rests numbers the waits for the pointer to rest, the latest of which is the last.
	rests int
	// barWaits reports whether a check of whether the dragged thumb rests waits.
	barWaits bool
	// pointed reports whether the pointer's cell is known, as it is once the pointer moved over the
	// window since the TUI opened or the terminal last lost focus.
	pointed bool
	// resting reports whether the pointer has rested on its cell, which unfolds the cut text there.
	resting bool
	// on reports whether gofi takes the mouse.
	on bool
}

// doubleClick is the longest time between the two clicks of a double-click on one zone.
const doubleClick = 400 * time.Millisecond

// New returns the mouse of a TUI that has drawn no frame yet.
//
// Parameters:
//   - deps: the clock, the setting, and what the mouse acts on.
//
// Returns:
//   - *Mouse: the mouse, with its zones and last click unset.
func New(deps *Deps) *Mouse {
	return &Mouse{
		at: time.Time{}, last: nil, clock: deps.Clock, state: deps.State, size: deps.Size, key: deps.Key,
		focus: deps.Focus, panel: deps.Panel, keys: deps.Keys, upNext: deps.UpNext, dialogs: deps.Dialogs,
		toasts: deps.Toasts, help: deps.Help, end: deps.End, zones: nil, drag: player.SeekDrag{}, bar: scrollbar.Drag{},
		ptr:      pointer{cell: uv.Size{}, y: scrollbar.Y{}, col: 0, row: 0, step: pixelsUnasked, turned: false},
		barMoved: time.Time{}, barWaits: false, cuts: nil, rests: 0, pointed: false, resting: false, on: deps.On,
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

// Keep keeps the zones and the cut texts of the frame on screen, which the next mouse message is
// looked up in.
//
// Parameters:
//   - zones: the zones, or nil while no frame keeps any.
//   - cuts: the cut texts, or nil while no frame keeps any.
func (m *Mouse) Keep(zones canvas.Zones, cuts canvas.Cuts) {
	m.zones, m.cuts = zones, cuts
}

// Msg handles the mouse messages.
//
// Filter has put them in cells. A press of the left button clicks the zone under the pointer, and
// the wheel scrolls it. A press on the progress bar or a scrollbar starts a drag that its release
// ends.
//
// A move over an entry of an open menu highlights it. While ui.mouse is off, every mouse message is
// dropped.
//
// It also takes the terminal's answers about pixel reports. It notes the terminal's focus reports
// and leaves them to the other parts.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was a mouse message or an answer about pixel reports.
func (m *Mouse) Msg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.pixelMsg(msg); ok {
		return cmd, true
	}

	if cmd, ok := m.barMsg(msg); ok {
		return cmd, true
	}

	if _, ok := msg.(tea.MouseMsg); !ok {
		return nil, m.other(msg)
	}

	if !m.on {
		return nil, true
	}

	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		m.resting = false

		return m.mouseDown(tea.Mouse(msg)), true
	case tea.MouseMotionMsg:
		m.pointed = true
		m.drag.Move(msg.X, m.state().Duration)
		m.hover(tea.Mouse(msg))

		return m.rest(tea.Mouse(msg)), true
	case tea.MouseReleaseMsg:
		load := m.barLoad()
		m.bar.End()

		return tea.Batch(load, m.drag.End(msg.X, m.state().Duration, m.keys)), true
	case tea.MouseWheelMsg:
		m.resting = false

		return m.mouseWheel(tea.Mouse(msg)), true
	default:
		return nil, true
	}
}

// On reports whether gofi takes the mouse. Off, the terminal keeps the mouse for its own selection,
// no zone is kept, and every mouse message is dropped.
//
// Returns:
//   - bool: whether gofi takes the mouse.
func (m *Mouse) On() bool {
	return m.on
}

// Reset forgets the zones, the last click, the drag, and how the terminal reports the pointer, such
// as for a TUI that opens on another terminal.
func (m *Mouse) Reset() {
	m.at, m.last, m.zones, m.drag, m.bar = time.Time{}, nil, nil, player.SeekDrag{}, scrollbar.Drag{}
	m.ptr = pointer{cell: uv.Size{}, y: scrollbar.Y{}, col: 0, row: 0, step: pixelsUnasked, turned: false}
	m.barMoved, m.barWaits, m.pointed, m.resting, m.cuts = time.Time{}, false, false, false, nil
}

// clickTag clicks a zone.
//
// A click with shift held on a row of a view whose rows the user picks several of picks a range, and
// one with ctrl held picks the row. A second click on the same zone within 400 ms of the first opens it
// when it opens, and starts the count over.
//
// A second click on a zone that toggles does nothing, so a double-click on it acts once. A zone that a
// view handles itself takes its clicks and double-clicks through that view.
//
// Parameters:
//   - tag: the tag of the zone, or nil for a click on no zone.
//   - mod: the modifiers held.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
func (m *Mouse) clickTag(tag any, mod tea.KeyMod) tea.Cmd {
	if cmd, ok := m.viewPick(tag, mod); ok {
		return cmd
	}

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

// doubleClick opens what a double-click hit, when the zone is one a double-click opens. That is an
// entry of the chrome's up next lists, or a zone that a view handles itself.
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

// endDrags ends a drag whose release never came. A scrollbar's list still loads where the thumb rests, and
// the progress bar seeks nowhere.
//
// Returns:
//   - tea.Cmd: the list's loads, or nil.
func (m *Mouse) endDrags() tea.Cmd {
	load := m.barLoad()

	m.drag, m.bar = player.SeekDrag{}, scrollbar.Drag{}

	return load
}

// leftClick handles a press of the left button.
//
// An open source, sort, or add source menu takes every click, and a click outside it closes it. The
// Sources view's remove dialog keeps every click from the zones outside it.
//
// The flow dialogs and the first run's Welcome dialog do the same, whichever of them is on top. A
// toast shows over them all and takes a click on it.
//
// A press no menu, dialog, or toast takes gives the focus to the panel it hits. A press on the
// progress bar starts a drag.
//
// Parameters:
//   - at: where the press came.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
func (m *Mouse) leftClick(at tea.Mouse) tea.Cmd {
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

	if cmd, ok := m.barPress(&zone); ok {
		return cmd
	}

	return m.clickTag(zone.Tag, at.Mod)
}

// mouseDown handles a press of a mouse button, and ends a drag whose release never came. The left
// button clicks, the right one opens a context menu, and the middle one plays or pauses over a
// player or adds a row to the queue.
//
// Parameters:
//   - at: where the press came and which button it was.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
func (m *Mouse) mouseDown(at tea.Mouse) tea.Cmd {
	load := m.endDrags()

	switch at.Button {
	case tea.MouseLeft:
		return tea.Batch(load, m.leftClick(at))
	case tea.MouseRight:
		return tea.Batch(load, m.rightClick(at))
	case tea.MouseMiddle:
		return tea.Batch(load, m.middleClick(at))
	default:
		return load
	}
}
