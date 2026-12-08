// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Dialog is the open dialog, such as a dialog of the add and link flows. It shows over the screen
// and takes every key press and paste but ctrl+c while it is open, in the compact and full
// layouts.
type Dialog interface {
	box.Drawer

	// Key handles a key press and reports whether the dialog closed.
	Key(key, text string) (tea.Cmd, bool)
	// Land takes in the outcome of one of the dialog's calls and returns the command it starts.
	// It reports whether the dialog closed and whether the message was the dialog's.
	Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool)
	// Click focuses the control at a place in the focus order and presses it when it is a
	// button. It reports whether the dialog closed.
	Click(at int) (tea.Cmd, bool)
	// Paste puts pasted text into the field in focus and returns the command it starts.
	Paste(text string) tea.Cmd
	// Release drops the values that must not remain after the dialog closes, such as a password.
	Release()
}

// FullOnly is a dialog too wide for the compact layout, such as the theme editor, which shows
// only in the full layout. A smaller window does not open it, and a toast says how large the
// window must be. A window that shrinks while it shows keeps it with what it holds, drawing
// nothing and taking no key, until the window grows back.
type FullOnly interface {
	// FullOnly names the dialog for the toast that says how large the window must be, such as
	// Theme editor.
	FullOnly() string
}

// OverPanel is a dialog that shows over the main panel of the full layout rather than over the
// screen, as the dialogs of gofi's own playlists do.
type OverPanel interface {
	// OverPanel marks the dialog.
	OverPanel()
}

// Drafter is a dialog that edits a theme, such as the theme editor.
//
// The screen paints in its draft while it is open, and a hidden one with unsaved edits refuses the
// dialogs that would take its place.
type Drafter interface {
	// Draft returns the theme as edited.
	Draft() *theme.Theme
	// Changed reports whether anything changed since the dialog opened.
	Changed() bool
}

// Tagged is a dialog whose zones have tags of its own, such as the theme editor's
// [EditorZone]s, which it takes the clicks on.
type Tagged interface {
	// ClickTag takes a click on a zone, and reports whether the dialog closed and whether the zone
	// was the dialog's.
	ClickTag(tag any) (cmd tea.Cmd, closed, ok bool)
}

// Scroller is a dialog with a list the wheel moves through, such as the stations of Import
// M3U/PLS.
type Scroller interface {
	// Scroll moves the list's cursor a step for a step of the wheel, wherever the focus is.
	//
	// Parameters:
	//   - key: keymap.Up for a step up, or keymap.Down for a step down.
	//
	// Returns:
	//   - tea.Cmd: the command the step starts, or nil.
	Scroll(key string) tea.Cmd
}

// Hoverer is a dialog with a menu that follows the pointer, such as the browser picker's menu of
// Add YouTube.
type Hoverer interface {
	// MenuOpen reports whether the dialog shows an open menu. While it does, the TUI has the
	// terminal report every move of the pointer.
	MenuOpen() bool
	// Hover puts the open menu's cursor on its entry at a place in the focus order. Any other
	// place leaves the cursor where it is.
	Hover(at int)
}

// Outcome is the outcome of one of a dialog's calls, which identifies the dialog and the call.
type Outcome interface {
	// Call returns the dialog that asked and the call's number in it.
	Call() (any, uint64)
}

// Spec is how the TUI opens a dialog package's dialogs and takes in their outcomes.
//
// Each dialog package defines the specs of its dialogs, and the TUI lists them.
type Spec struct {
	// Open opens the dialog a view's ask names, over the runtime. It reports false for a message
	// that is no ask of it, and may answer an ask with no dialog, such as one for a library gofi
	// does not keep here.
	Open func(rt *Runtime, msg tea.Msg) (Dialog, tea.Cmd, bool)
	// Land takes in an outcome of the dialogs, whether the dialog still shows or not, such as a
	// station added, or is nil for dialogs whose outcomes the dialog alone takes. It reports false
	// for a message that is no outcome of them.
	Land func(rt *Runtime, msg tea.Msg) (tea.Cmd, bool)
	// Stray takes in an outcome of the dialogs that landed once the dialog that asked for it was
	// no longer open, given the dialog open now, or is nil for dialogs whose outcomes never stray.
	//
	// It reports false for a message that is no such outcome.
	Stray func(msg tea.Msg, open Dialog) bool
}

// Runtime is what the TUI hands each dialog to run its work outside the update loop.
type Runtime struct {
	// Ctx is the context the dialog's work derives from, which ends as the TUI stops.
	Ctx context.Context //nolint:containedctx // The dialogs start their work from the TUI's own context.
	// Run turns work into a command that runs outside the update loop and delivers its message.
	Run ask.Run
	// Now returns the time, which a dialog's countdowns count from.
	Now func() time.Time
}

// ControlZone is a control of the open dialog, such as a field or a button of Add Navidrome /
// Subsonic. A click on it reaches the dialog's [Dialog.Click].
type ControlZone struct {
	// Index is the control's place in the dialog's focus order.
	Index int
}

// BeneathZone is a control of the dialog that shows beneath the others, such as a button of the
// first run's Welcome dialog. A click on it reaches that dialog's [Dialog.Click] while no other
// dialog shows over it.
type BeneathZone struct {
	// Index is the control's place in the dialog's focus order.
	Index int
}

// EditorZone is a control of the theme editor, such as a field, the appearance choice or a token
// of the list.
//
// A stepper's arrow and a button are zones too. A click on it goes to the theme editor.
type EditorZone struct {
	// Control is the control's place in the editor's focus order.
	Control int
	// Item is the token's place in design order for the list, or the appearance's place in the
	// choice. It is -1 or 1 for a stepper's arrows, and 0 for any other control.
	Item int
}

// shows reports whether a dialog shows in a layout: in the compact and full layouts, or only in
// the full layout for a [FullOnly] dialog.
//
// Parameters:
//   - open: the dialog.
//   - mode: the layout.
//
// Returns:
//   - bool: whether the dialog shows.
func shows(open Dialog, mode layout.Mode) bool {
	if _, full := open.(FullOnly); full {
		return mode == layout.Full
	}

	return layout.Browses(mode)
}

// showsOverPanel reports whether a dialog shows over the main panel in a layout: an
// [OverPanel] dialog does in the full layout.
//
// Parameters:
//   - open: the dialog.
//   - mode: the layout.
//
// Returns:
//   - bool: whether the dialog shows over the main panel.
func showsOverPanel(open Dialog, mode layout.Mode) bool {
	_, over := open.(OverPanel)

	return over && mode == layout.Full
}

// Claim reports how a dialog takes a message:
//   - as the outcome of the call it waits for.
//   - as an outcome of its own that it does not wait for, which it drops.
//   - as no outcome of its own.
//
// Every [Outcome] names the dialog that asked and the call's number in it.
//
// Parameters:
//   - owner: the dialog.
//   - gen: the number of the call the dialog waits for.
//   - msg: the message.
//
// Returns:
//   - current: whether the message is the outcome of the call the dialog waits for.
//   - mine: whether the message is an outcome of one of the dialog's calls.
//
//nolint:nonamedreturns // Same-type returns need names.
func Claim(owner any, gen uint64, msg tea.Msg) (current, mine bool) {
	result, ok := msg.(Outcome)
	if !ok {
		return false, false
	}

	asked, of := result.Call()

	mine = asked != nil && asked == owner

	return mine && of == gen, mine
}
