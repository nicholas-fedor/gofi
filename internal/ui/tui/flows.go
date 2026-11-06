// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/lineup"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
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

// flowKey hands a key press to the open flow dialog, or to the Welcome dialog when no flow
// dialog shows over it. Neither takes ctrl+c.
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
		return m.welcomeKey(key, text), true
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
// not: an added server or station, the scan the first run started, and the first run's
// dismissal, whose failure is logged.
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
	case welcomeDismissedMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not keep the first run dismissed")
		}

		return nil, true
	default:
		if cmd, ok := m.stationOutcome(msg); ok {
			return cmd, true
		}

		return m.secretsOutcome(msg)
	}
}

// sourceOutcome takes in the outcomes of the flows that change the sources whether their dialog
// still shows or not: a source added or signed in to again, a source edited or renamed, and a
// call that hands over to the secrets store. The sign-in of an account dialog that closed before
// its start landed is closed.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) sourceOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case signin.ServerAddedMsg:
		if msg.Relinked {
			return m.landRelink(&msg), true
		}

		return m.landServer(&msg), true
	case signin.SourceEditedMsg:
		return m.landEdit(&msg), true
	case signin.SourceRenamedMsg:
		return m.landRename(&msg), true
	case accountdialog.SecretsMsg:
		return m.landAccountSecrets(&msg), true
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
		if cmd, ok := m.view.welcome.Land(msg); ok {
			return cmd, true
		}
	}

	return landed, ours
}

// landRelink takes in the outcome of signing in to a server again. The server's new connection
// takes the old one's place in the sources. It is tested at once, so its card shows whether it
// works. While it is the active source, it is listed again. A failed sign-in is logged unless its
// dialog stopped it as it closed. The dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the server and list the sources again, or nil when the
//     sign-in failed.
func (m *Model) landRelink(msg *signin.ServerAddedMsg) tea.Cmd {
	if msg.Err != nil {
		m.warnFailed(msg.Err, "could not sign in to the server")

		return nil
	}

	src := msg.Conn

	return m.replaceSource(&src)
}

// replaceSource puts a source signed in to again or edited in the old one's place in the sources.
// It tests the source at once, so its card shows whether it works. While the source is the active
// one, it lists the source again. The Sources view's cursor stays on the card it was on, which
// moves when a renamed source sorts elsewhere.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources again.
func (m *Model) replaceSource(src *source.Connection) tea.Cmd {
	var refresh tea.Cmd

	focused, _ := m.view.sources.FocusedSource()

	if m.lineup.Replace(src) {
		refresh = m.refreshSource()
	}

	m.view.sources.Follow(focused.Key)

	return tea.Batch(m.sourcesChanged(sourcesview.ChangedMsg{Switched: false}), m.view.sources.Open(), refresh,
		m.view.sources.Test(src.Key))
}

// landServer takes in the outcome of adding a server. An added server joins the sources in display
// order, as a server added before startup does. It carries its album count when the server gave
// one. It is tested at once, so its card shows whether it works. A failed add is logged unless its
// dialog stopped it as it closed. The dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the new server and list the sources, or nil when the add
//     failed.
func (m *Model) landServer(msg *signin.ServerAddedMsg) tea.Cmd {
	if msg.Err != nil {
		m.warnFailed(msg.Err, "could not add the source")

		return nil
	}

	src := msg.Conn
	if msg.Albums >= 0 {
		m.lineup.Tallied(src.Key, lineup.Albums, msg.Albums)
	}

	return m.joinSource(&src)
}

// joinSource adds a new source to the sources in display order and tests it at once, so its card
// shows whether it works.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources.
func (m *Model) joinSource(src *source.Connection) tea.Cmd {
	m.lineup.Add(src)

	return tea.Batch(m.sourcesChanged(sourcesview.ChangedMsg{Switched: false}), m.view.sources.Open(),
		m.view.sources.Test(src.Key))
}

// warnFailed logs a failed add, sign-in or edit of a source, unless its dialog stopped the call
// as it closed.
//
// Parameters:
//   - err: the failure.
//   - msg: the log message, such as could not add the source.
func (m *Model) warnFailed(err error, msg string) {
	if !errors.Is(err, context.Canceled) {
		m.log.Warn().Err(err).Msg(msg)
	}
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

	return true
}

// drawDialogs draws the Welcome dialog of the first run and the open flow dialog over it, in the
// area the dialogs show over. In the full layout that is every row above the player. In the compact
// layout it is the inside of the main panel. Each is fitted to the area as [dialog.DrawFitted] fits
// it. A dialog of gofi's own playlists shows over the main panel of the full layout instead.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawDialogs(cv *canvas.Canvas, vw *view, pal *style.Palette) {
	area := dialogArea(cv.Width(), cv.Height())

	if vw.welcome != nil {
		dialog.DrawFitted(cv, &area, vw.welcome, pal)
	}

	if !vw.dialogShows(cv.Width(), cv.Height()) {
		return
	}

	if dialog.ShowsOverPanel(vw.dialog, layout.For(cv.Width(), cv.Height())) {
		area = mainPanelRect(cv.Width(), cv.Height())
	}

	dialog.DrawFitted(cv, &area, vw.dialog, pal)
}
