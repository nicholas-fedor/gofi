// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// flowDialog is a dialog of the add and link flows. It shows over the screen and takes every
// key press and paste but ctrl+c while it is open, in the compact and full layouts.
type flowDialog interface {
	// key handles a key press and reports whether the dialog closed.
	key(key, text string) (tea.Cmd, bool)
	// land takes in the outcome of one of the dialog's calls, returns the command it starts,
	// and reports whether the dialog closed and whether the message was the dialog's.
	land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool)
	// click focuses the control at a place in the focus order, presses it when it is a button,
	// and reports whether the dialog closed.
	click(at int) (tea.Cmd, bool)
	// paste puts pasted text into the field in focus and returns the command it starts.
	paste(text string) tea.Cmd
	// release drops what the dialog holds that must not outlive it, such as a password.
	release()
	// draw draws the dialog in the middle of area.
	draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette)
}

// serverAddedMsg delivers the outcome of adding a server, or of signing in to one again. A
// server added or signed in to changes the sources whether its dialog still shows or not.
type serverAddedMsg struct {
	// err is the failure, or nil when the server was added or signed in to.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// conn is the server's connection.
	conn accounts.Connection
	// albums is how many albums the server holds, or noCount when it did not say.
	albums int
	// gen is the call's number in its dialog.
	gen uint64
	// relinked reports whether the user signed in to a server already added.
	relinked bool
}

// The dialogs of the flows.
var (
	_ flowDialog = (*subsonicDialog)(nil)
	_ flowDialog = (*stationDialog)(nil)
	_ flowDialog = (*jellyfinDialog)(nil)
	_ flowDialog = (*plexDialog)(nil)
	_ flowDialog = (*soundcloudDialog)(nil)
	_ flowDialog = (*themeEditor)(nil)
	_ fullDialog = (*themeEditor)(nil)
)

// closeDialog closes the open flow dialog, dropping what it holds. The dialog is gone by the
// time it drops it, so the theme editor repaints the screen without its draft.
func (m *Model) closeDialog() {
	dialog := m.view.dialog
	if dialog == nil {
		return
	}

	m.view.dialog = nil

	dialog.release()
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
		cmd, closed := m.view.dialog.key(key, text)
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
			return m.view.dialog.paste(msg.Content), true
		case m.view.welcome != nil:
			return m.view.welcome.paste(msg.Content), true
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
	case stationAddedMsg:
		return m.landStation(&msg), true
	case libraryScannedMsg:
		return m.landScan(&msg), true
	case welcomeDismissedMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not keep the first run dismissed")
		}

		return nil, true
	default:
		if cmd, ok := m.radioOutcome(msg); ok {
			return cmd, true
		}

		return m.secretsOutcome(msg)
	}
}

// sourceOutcome takes in the outcomes of the flows that change the sources whether their dialog
// still shows or not: a server added or signed in to again, a YouTube or SoundCloud source added
// or signed in to again, and a source edited.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) sourceOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case serverAddedMsg:
		if msg.relinked {
			return m.landRelink(&msg), true
		}

		return m.landServer(&msg), true
	case youtubeAddedMsg:
		return m.landYouTube(&msg), true
	case sourceEditedMsg:
		return m.landEdit(&msg), true
	default:
		return m.soundcloudOutcome(msg)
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
		if cmd, closed, ok := m.view.dialog.land(msg); ok {
			if closed {
				m.closeDialog()
			}

			return tea.Batch(landed, cmd), true
		}
	}

	if m.view.welcome != nil {
		if cmd, ok := m.view.welcome.land(msg); ok {
			return cmd, true
		}
	}

	return landed, ours
}

// landRelink takes in the outcome of signing in to a server again. The server's new connection
// takes the old one's place in the sources and is tested at once, so its card shows whether it
// works, and while it is the active source, it is listed again. A failed sign-in is logged, and
// its dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the server and list the sources again, or nil when the
//     sign-in failed.
func (m *Model) landRelink(msg *serverAddedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not sign in to the server")

		return nil
	}

	return m.replaceSource(serverSource(&msg.conn))
}

// replaceSource puts a source signed in to again or edited in the old one's place in the sources
// and tests it at once, so its card shows whether it works, and lists it again while it is the
// active source. The Sources view's cursor stays on the card it was on, which moves when a
// renamed source sorts elsewhere.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources again.
func (m *Model) replaceSource(src Source) tea.Cmd {
	var refresh tea.Cmd

	focused, _ := m.view.sources.focused()

	if m.lineup.replace(src) {
		refresh = m.refreshSource()
	}

	m.view.sources.follow(focused.Key)

	return tea.Batch(m.sourcesChanged(sourcesChangedMsg{switched: false}), m.view.sources.open(), refresh,
		m.view.sources.testKey(src.Key))
}

// landServer takes in the outcome of adding a server. An added server joins the sources in
// display order, with its album count when the server gave one, as a server added before
// startup does, and is tested at once, so its card shows whether it works. A failed add is
// logged, and its dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the new server and list the sources, or nil when the add
//     failed.
func (m *Model) landServer(msg *serverAddedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not add the server")

		return nil
	}

	src := serverSource(&msg.conn)
	if msg.albums >= 0 {
		m.lineup.tallied(src.Key, kindAlbums, msg.albums)
	}

	return m.joinSource(src)
}

// joinSource adds a new source to the sources in display order and tests it at once, so its card
// shows whether it works.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources.
func (m *Model) joinSource(src Source) tea.Cmd {
	m.lineup.add(src)

	return tea.Batch(m.sourcesChanged(sourcesChangedMsg{switched: false}), m.view.sources.open(),
		m.view.sources.testKey(src.Key))
}

// openDialog opens a flow dialog over the screen, in place of one already open, unless a theme
// editor hidden below the full layout holds unsaved edits, which refuses the dialog and drops
// it, as refuseFlow says.
//
// Parameters:
//   - dialog: the dialog.
//
// Returns:
//   - bool: whether the dialog opened, so its caller starts what it asks for as it opens.
func (m *Model) openDialog(dialog flowDialog) bool {
	if m.refuseFlow() {
		dialog.release()

		return false
	}

	m.closeDialog()

	m.view.dialog = dialog

	return true
}

// drawDialogs draws the Welcome dialog of the first run and the open flow dialog over it, in
// the area dialogArea gives them, each fitted to it as drawFitted fits it. A dialog of gofi's own
// playlists shows over the main panel of the full layout instead.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawDialogs(cv *canvas.Canvas, vw *view, pal *style.Palette) {
	area := dialogArea(cv.Width(), cv.Height())

	if vw.welcome != nil {
		drawFitted(cv, &area, vw.welcome, pal)
	}

	if !vw.dialogShows(cv.Width(), cv.Height()) {
		return
	}

	if _, over := vw.dialog.(panelDialog); over && layout.For(cv.Width(), cv.Height()) == layout.Full {
		area = mainPanelRect(cv.Width(), cv.Height())
	}

	drawFitted(cv, &area, vw.dialog, pal)
}
