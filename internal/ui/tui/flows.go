// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
	draw(cv *canvas.Canvas, area *rect, pal *palette)
}

// serverAddedMsg delivers the outcome of adding a server, or of signing in to one again. A
// server added or signed in to changes the sources whether its dialog still shows or not.
type serverAddedMsg struct {
	// err is the failure, or nil when the server was added or signed in to.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// conn is the server's connection.
	conn remote.Connection
	// albums is how many albums the server holds, or noCount when it did not say.
	albums int
	// gen is the call's number in its dialog.
	gen uint64
	// relinked reports whether the user signed in to a server already added.
	relinked bool
}

// Status lines the flows write in their own words.
const (
	// missingCopy starts the status line that names a field left empty.
	missingCopy = "Enter the "
	// wrongLoginCopy is the status line of a refused login.
	wrongLoginCopy = "Wrong username or password"
	// badURLCopy is the status line of an address that is not http or https.
	badURLCopy = "The server URL starts with http:// or https://"
	// noSecretsCopy is the status line when no secrets store can keep the credentials.
	noSecretsCopy = "No secrets store to keep the credentials in"
	// secretsLockedCopy is the status line when the secrets file needs its passphrase.
	secretsLockedCopy = "The secrets file is locked"
	// quickConnectOffCopy is the status line of a Jellyfin server with Quick Connect off.
	quickConnectOffCopy = "Quick Connect is off on this server"
	// signInToCopy starts the title of a dialog that signs in to a server again.
	signInToCopy = "Sign in to "
	// noCount stands for an album count the server did not give.
	noCount = -1
)

// The dialogs of the flows.
var (
	_ flowDialog = (*subsonicDialog)(nil)
	_ flowDialog = (*stationDialog)(nil)
	_ flowDialog = (*jellyfinDialog)(nil)
	_ flowDialog = (*plexDialog)(nil)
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
	case key == quitKey:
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

	if !browses(modeFor(m.width, m.height)) {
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
	switch msg := msg.(type) {
	case serverAddedMsg:
		if msg.relinked {
			return m.landRelink(&msg), true
		}

		return m.landServer(&msg), true
	case youtubeAddedMsg:
		return m.landYouTube(&msg), true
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

// replaceSource puts a source signed in to again in the old one's place in the sources and tests
// it at once, so its card shows whether it works, and lists it again while it is the active
// source.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources again.
func (m *Model) replaceSource(src Source) tea.Cmd {
	var refresh tea.Cmd

	if m.lineup.replace(src) {
		refresh = m.refreshSource()
	}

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

// openDialog opens a flow dialog over the screen, in place of one already open.
//
// Parameters:
//   - dialog: the dialog.
func (m *Model) openDialog(dialog flowDialog) {
	m.closeDialog()

	m.view.dialog = dialog
}

// drawDialogs draws the Welcome dialog of the first run and the open flow dialog over it, in
// the area dialogArea gives them, each fitted to it as drawFitted fits it. A dialog of gofi's own
// playlists shows over the main panel of the full layout instead.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawDialogs(cv *canvas.Canvas, vw *view, pal *palette) {
	area := dialogArea(cv.Width(), cv.Height())

	if vw.welcome != nil {
		drawFitted(cv, &area, vw.welcome, pal)
	}

	if !vw.dialogShows(cv.Width(), cv.Height()) {
		return
	}

	if _, over := vw.dialog.(panelDialog); over && modeFor(cv.Width(), cv.Height()) == modeFull {
		area = mainPanelRect(cv.Width(), cv.Height())
	}

	drawFitted(cv, &area, vw.dialog, pal)
}

// failedStatus returns the status line of a failed call: the failures the flows name in their
// own words, or the error's text with its first letter in capitals. Errors never carry a
// password or a token, because the clients redact the addresses they report.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - flowStatus: the status line.
func failedStatus(err error) flowStatus {
	text := capitalized(err.Error())

	switch {
	case errors.Is(err, subsonic.ErrBadCredentials):
		text = wrongLoginCopy
	case errors.Is(err, subsonic.ErrBadURL):
		text = badURLCopy
	case errors.Is(err, errNoSecrets), errors.Is(err, secrets.ErrUnavailable):
		text = noSecretsCopy
	case errors.Is(err, errSecretsLocked):
		text = secretsLockedCopy
	case errors.Is(err, remote.ErrLinkExpired):
		text = codeExpiredCopy
	case errors.Is(err, jellyfin.ErrQuickConnectOff):
		text = quickConnectOffCopy
	case errors.Is(err, jellyfin.ErrBadCredentials):
		text = wrongLoginCopy
	case passphraseFailure(err) != nil:
		text = capitalized(passphraseFailure(err).Error())
	default:
		// The error says what failed.
	}

	return flowStatus{text: text, tone: toneFailed}
}

// signInDialogTitle returns the title of a dialog that signs in to a server again.
//
// Parameters:
//   - name: the server's name.
//
// Returns:
//   - string: the title, such as "Sign in to Navidrome".
func signInDialogTitle(name string) string {
	return signInToCopy + name
}
