// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Host opens, routes and closes the dialogs.
//
// It holds the dialog open over the screen and the one beneath the others, such as the first run's
// Welcome dialog, and notes a dialog refused for its toast.
type Host struct {
	// dialog is the dialog open over the screen, such as Add Navidrome / Subsonic, or nil.
	dialog Dialog
	// beneath is the dialog beneath the others, the first run's Welcome dialog, which shows in
	// place of the open tab, or nil once it closed.
	beneath Dialog
	// runtime is what each dialog runs its work under.
	runtime *Runtime
	// toasts shows the toasts the host raises, in the same update.
	toasts Notifier
	// specs returns the specs of every dialog, read again for each message so each spec reads
	// the TUI's options as they are.
	specs func() []Spec
	// closeSettings closes the Settings view, which a dialog beneath the others shows in place
	// of.
	closeSettings func()
	// repaint repaints the screen, which paints in the theme editor's draft while it is open.
	repaint func()
	// refused reports whether a dialog was refused since the last update, which a toast says.
	refused bool
}

// HostDeps is what a [Host] opens its dialogs with and tells of what it opens.
type HostDeps struct {
	// Runtime is what each dialog runs its work under.
	Runtime *Runtime
	// Toasts shows the toasts the host raises.
	Toasts Notifier
	// Specs returns the specs of every dialog.
	Specs func() []Spec
	// CloseSettings closes the Settings view.
	CloseSettings func()
	// Repaint repaints the screen.
	Repaint func()
}

// Notifier shows a toast in the same update that raises it.
type Notifier interface {
	// Push shows a toast and returns the command of its timer.
	Push(kind ask.Kind, title, body string) tea.Cmd
}

// beneath is a dialog that shows in place of the open tab and the Settings view, beneath the other
// dialogs, such as the first run's Welcome dialog.
//
// The other dialogs open over it and close back to it.
type beneath interface {
	// Beneath marks the dialog.
	Beneath()
}

// Copy of the toasts the host raises, from the theme toasts legend.
const (
	// tooSmallTitle says how large a window a dialog needs, as in Theme editor needs 120×28.
	tooSmallTitle = "%s needs %d×%d"
	// windowSizeBody says how large the window is, as in This window is 80×24.
	windowSizeBody = "This window is %d×%d"
	// editorHeldTitle says the theme editor's edits come first, in the warning toast of a dialog
	// refused while the editor holds edits out of sight.
	editorHeldTitle = "Finish the theme first"
	// editorHeldBody says how the editor shows again.
	editorHeldBody = "Make the window larger"
)

// NewHost returns a host with no dialog open.
//
// Parameters:
//   - deps: the runtime, the toasts, the specs and what the host closes and repaints.
//
// Returns:
//   - *Host: the host.
func NewHost(deps *HostDeps) *Host {
	return &Host{
		dialog: nil, beneath: nil, runtime: deps.Runtime, toasts: deps.Toasts, specs: deps.Specs,
		closeSettings: deps.CloseSettings, repaint: deps.Repaint, refused: false,
	}
}

// Ask opens the dialog a view's message requests.
//
// A dialog beneath the others shows in place of the open tab and the Settings view, which it
// closes. A dialog that shows only in the full layout opens in no smaller window, and a warning
// toast says how large the window must be.
//
// Parameters:
//   - msg: the message.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
//   - bool: whether the message asked for a dialog.
func (h *Host) Ask(msg tea.Msg, width, height int) (tea.Cmd, bool) {
	for _, spec := range h.specs() {
		opened, cmd, ok := spec.Open(h.runtime, msg)
		if !ok {
			continue
		}

		if opened == nil {
			return cmd, true
		}

		if _, under := opened.(beneath); under {
			h.closeSettings()
			h.closeBeneath()

			h.beneath = opened

			return cmd, true
		}

		if full, ok := opened.(FullOnly); ok && layout.For(width, height) != layout.Full {
			opened.Release()

			title := fmt.Sprintf(tooSmallTitle, full.FullOnly(), layout.FullMinWidth, layout.FullMinHeight)

			return h.toasts.Push(ask.Warning, title, fmt.Sprintf(windowSizeBody, width, height)), true
		}

		if !h.open(opened, width, height) {
			return nil, true
		}

		return cmd, true
	}

	return nil, false
}

// BeneathOpen reports whether the dialog beneath the others, the first run's Welcome dialog, is
// open.
//
// Returns:
//   - bool: whether it is open.
func (h *Host) BeneathOpen() bool {
	return h.beneath != nil
}

// Covers reports whether a dialog is open over the screen or beneath the others.
//
// Returns:
//   - bool: whether either is open.
func (h *Host) Covers() bool {
	return h.dialog != nil || h.beneath != nil
}

// Draft returns the theme the open theme editor edits, which the screen paints in while the
// editor is open.
//
// Returns:
//   - *theme.Theme: the draft, or nil.
//   - bool: whether a theme editor is open.
func (h *Host) Draft() (*theme.Theme, bool) {
	drafter, ok := h.dialog.(Drafter)
	if !ok {
		return nil, false
	}

	return drafter.Draft(), true
}

// LandSpecs takes in an outcome of the dialogs whose specs land it, whether the dialog still shows
// or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (h *Host) LandSpecs(msg tea.Msg) (tea.Cmd, bool) {
	for _, spec := range h.specs() {
		if spec.Land == nil {
			continue
		}

		if cmd, ok := spec.Land(h.runtime, msg); ok {
			return cmd, true
		}
	}

	return nil, false
}

// Opened reports whether a dialog is open over the screen, even where the layout does not show it.
//
// Returns:
//   - bool: whether a dialog is open.
func (h *Host) Opened() bool {
	return h.dialog != nil
}

// Refuse refuses a dialog while a hidden theme editor has unsaved edits, which the dialog would
// drop as it took the editor's place.
//
// It notes the refusal for its toast. The editor keeps its edits and shows again once the window
// grows back.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether the dialog is refused.
func (h *Host) Refuse(width, height int) bool {
	if !h.editorHeld(width, height) {
		return false
	}

	h.refused = true

	return true
}

// RefusedToast raises the warning toast of a dialog refused since the last update.
//
// Returns:
//   - tea.Cmd: the toast's timer, or nil when nothing was refused.
func (h *Host) RefusedToast() tea.Cmd {
	if !h.refused {
		return nil
	}

	h.refused = false

	return h.toasts.Push(ask.Warning, editorHeldTitle, editorHeldBody)
}

// Stray takes in an outcome that landed after the dialog that asked for it closed, which the spec
// of its dialogs drops, such as a sign-in started for an account dialog no longer open.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether the message was such an outcome.
func (h *Host) Stray(msg tea.Msg) bool {
	for _, spec := range h.specs() {
		if spec.Stray != nil && spec.Stray(msg, h.dialog) {
			return true
		}
	}

	return false
}

// close closes the dialog open over the screen, dropping what it holds.
//
// The host removes the dialog before the dialog drops what it holds. The theme editor then
// repaints the screen without its draft.
func (h *Host) close() {
	open := h.dialog
	if open == nil {
		return
	}

	h.dialog = nil

	open.Release()
}

// closeBeneath closes the dialog beneath the others, the first run's Welcome dialog, dropping what
// it holds.
func (h *Host) closeBeneath() {
	under := h.beneath
	if under == nil {
		return
	}

	h.beneath = nil

	under.Release()
}

// editorHeld reports whether the theme editor holds edits it has not saved while it is open in a
// window smaller than the full layout.
//
// There it neither shows nor takes keys.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether a hidden editor holds unsaved edits.
func (h *Host) editorHeld(width, height int) bool {
	editor, ok := h.dialog.(Drafter)

	return ok && !h.shows(width, height) && editor.Changed()
}

// open opens a dialog over the screen, in place of one already open.
//
// A theme editor hidden below the full layout that holds unsaved edits refuses the dialog and drops
// it. The refusal is noted for its toast.
//
// Parameters:
//   - opened: the dialog.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - bool: whether the dialog opened. Its caller starts the dialog's opening command only then.
func (h *Host) open(opened Dialog, width, height int) bool {
	if h.Refuse(width, height) {
		opened.Release()

		return false
	}

	h.close()

	h.dialog = opened
	h.repaint()

	return true
}

// Area returns the part of the window the dialogs and the help overlay show over. In the compact
// layout it is the inside of the main panel, below the header and the tab strip. A box then never
// mixes its corners with the panel's. In the full layout it is every row above the Now playing
// panel, across the whole width, as the boards place them. In a smaller window it is every row
// above the player.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - layout.Rect: the area.
func Area(width, height int) layout.Rect {
	mode := layout.For(width, height)
	if mode == layout.Compact {
		panel := layout.MainPanel(width, height)

		return layout.Rect{
			Col: panel.Col + 1, Row: panel.Row + 1, Width: panel.Width - style.BorderCells,
			Height: panel.Height - style.BorderCells,
		}
	}

	below := layout.CompactPlayerRows
	if mode == layout.Full {
		below = layout.NowPlayingRows
	}

	return layout.Rect{Col: 0, Row: 0, Width: width, Height: height - below}
}
