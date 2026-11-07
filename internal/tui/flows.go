// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// closeDialog closes the open flow dialog, dropping what it holds. The dialog is gone by the
// time it drops it, so the theme editor repaints the screen without its draft.
func (m *Model) closeDialog() {
	open := m.view.dialog
	if open == nil {
		return
	}

	m.view.dialog = nil

	open.Release()
}

// flowKey hands a key press to the open flow dialog, or to the dialog beneath it, the first run's
// Welcome dialog, when no flow dialog shows over it. Neither takes ctrl+c.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether a dialog took the key.
func (m *Model) flowKey(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Quit:
		return nil, false
	case m.view.dialogShows(m.width, m.height):
		cmd, closed := m.view.dialog.Key(key, text)
		if closed {
			m.closeDialog()
		}

		return cmd, true
	case m.view.welcome != nil:
		cmd, closed := m.view.welcome.Key(key, text)
		if closed {
			m.closeWelcome()
		}

		return cmd, true
	default:
		return nil, false
	}
}

// flowMsg hands a message to the flows: the outcomes of their calls, and every key press but
// ctrl+c and every paste while one of their dialogs shows in the compact or full layout. The
// open flow dialog takes them before the Welcome dialog under it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the flows took the message.
func (m *Model) flowMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.flowReply(msg); ok {
		return cmd, true
	}

	if !layout.Browses(layout.For(m.width, m.height)) {
		return nil, false
	}

	switch msg := msg.(type) {
	case tea.PasteMsg:
		switch {
		case m.view.dialogShows(m.width, m.height):
			return m.view.dialog.Paste(msg.Content), true
		case m.view.welcome != nil:
			return m.view.welcome.Paste(msg.Content), true
		default:
			return nil, false
		}
	case tea.KeyPressMsg:
		return m.flowKey(msg.String(), msg.Text)
	default:
		return nil, false
	}
}

// flowOutcome takes in the outcomes that change the model whether their dialog still shows or
// not: the sources' changes, the scan the first run started, and the outcomes the dialogs' specs
// and the theme dialogs land.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) flowOutcome(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.sourceOutcome(msg); ok {
		return cmd, true
	}

	switch msg := msg.(type) {
	case live.ScannedMsg:
		return m.landScan(&msg), true
	default:
		if cmd, ok := m.dialogLand(msg); ok {
			return cmd, true
		}

		return m.themeOutcome(msg)
	}
}

// sourceOutcome hands the Sources view the outcomes of the account dialog that change the sources,
// whether the dialog still shows or not: a source added or signed in to again, and a source edited
// or renamed. The sign-in of an account dialog that closed before its start landed is closed.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) sourceOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg.(type) {
	case signin.ServerAddedMsg, signin.SourceEditedMsg, signin.SourceRenamedMsg:
		return m.view.partMsg(tabSources, msg), true
	default:
		return nil, accountdialog.StopStrayStart(msg, m.view.dialog)
	}
}

// flowReply takes in the outcomes of the flows' calls: the ones that change the model whatever
// dialog shows, and the replies the open dialog and the Welcome dialog wait for.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was the flows'.
func (m *Model) flowReply(msg tea.Msg) (tea.Cmd, bool) {
	landed, ours := m.flowOutcome(msg)

	if m.view.dialog != nil {
		if cmd, closed, ok := m.view.dialog.Land(msg); ok {
			if closed {
				m.closeDialog()
			}

			return tea.Batch(landed, cmd), true
		}
	}

	if m.view.welcome != nil {
		if cmd, closed, ok := m.view.welcome.Land(msg); ok {
			if closed {
				m.closeWelcome()
			}

			return tea.Batch(landed, cmd), true
		}
	}

	return landed, ours
}

// openDialog opens a flow dialog over the screen, in place of one already open. A theme editor
// hidden below the full layout that holds unsaved edits refuses the dialog and drops it. The
// refusal is noted for its toast.
//
// Parameters:
//   - opened: the dialog.
//
// Returns:
//   - bool: whether the dialog opened, so its caller starts what it asks for as it opens.
func (m *Model) openDialog(opened dialog.Dialog) bool {
	if m.refuseFlow() {
		opened.Release()

		return false
	}

	m.closeDialog()

	m.view.dialog = opened
	m.repaint()

	return true
}

// closeWelcome closes the dialog beneath the others, the first run's Welcome dialog, dropping what
// it holds.
func (m *Model) closeWelcome() {
	beneath := m.view.welcome
	if beneath == nil {
		return
	}

	m.view.welcome = nil

	beneath.Release()
}

// drawDialogs draws the Welcome dialog of the first run and the open flow dialog over it, in the
// area the dialogs show over. In the full layout that is every row above the player. In the compact
// layout it is the inside of the main panel. Each is fitted to the area as [box.DrawFitted] fits
// it. A dialog of gofi's own playlists shows over the main panel of the full layout instead.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawDialogs(cv *canvas.Canvas, vw *view, pal *style.Palette) {
	area := chrome.DialogArea(cv.Width(), cv.Height())

	if vw.welcome != nil {
		box.DrawFitted(cv, &area, vw.welcome, pal)
	}

	if !vw.dialogShows(cv.Width(), cv.Height()) {
		return
	}

	if dialog.ShowsOverPanel(vw.dialog, layout.For(cv.Width(), cv.Height())) {
		area = chrome.MainPanel(cv.Width(), cv.Height())
	}

	box.DrawFitted(cv, &area, vw.dialog, pal)
}
