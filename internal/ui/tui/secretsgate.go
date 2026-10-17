// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"runtime"

	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
)

// SecretsKeeper opens the secrets store the add and sign-in flows keep credentials in, and keeps
// them in the encrypted secrets file once the user picks it. Its calls run outside the update
// loop, and credentials never fall back to plaintext.
type SecretsKeeper interface {
	// CheckSecrets opens the secrets store, or says why it cannot be opened.
	CheckSecrets(ctx context.Context) error
	// KeepSecretsFile creates or unlocks the encrypted secrets file, asking through ask, and
	// keeps credentials in it from now on.
	KeepSecretsFile(ctx context.Context, ask secrets.Asker) error
}

// serverFlowKind names a flow that keeps credentials.
type serverFlowKind int

// serverFlow is a flow that keeps credentials, which opens once they have somewhere to go.
type serverFlow struct {
	// form is what the Add YouTube dialog's form held as it handed over, or nil.
	form *youtubedialog.Form
	// key is the server a sign-in is for, or "" for an add.
	key string
	// kind is the flow.
	kind serverFlowKind
}

// secretsCheckedMsg delivers whether the secrets store opened for a flow.
type secretsCheckedMsg struct {
	// err is why the store did not open, or nil.
	err error
	// flow is the flow that waits for the store.
	flow serverFlow
	// choice is the choice the No keyring available dialog opens with, when it opens.
	choice int
}

// secretsKeptMsg delivers the outcome of keeping credentials in the secrets file for a flow.
type secretsKeptMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the flow that waits for the store.
	flow serverFlow
	// picked reports whether the user picked the file in the No keyring available dialog.
	picked bool
}

// The flows that keep credentials.
const (
	// flowNavidrome is the Add Navidrome / Subsonic dialog.
	flowNavidrome serverFlowKind = iota + 1
	// flowJellyfin is the Add Jellyfin dialog.
	flowJellyfin
	// flowPlex is the Link Plex dialog for a new server.
	flowPlex
	// flowSignIn is the dialog that signs in to a server again.
	flowSignIn
	// flowScrobbleLink is the dialog that links the scrobbling service the flow's key names.
	flowScrobbleLink
	// flowScrobbleUnlink is the dialog that asks before the scrobbling service the flow's key
	// names is unlinked.
	flowScrobbleUnlink
	// flowYouTube is the Add YouTube dialog, which opens before the secrets store does, since
	// only its Google account keeps credentials.
	flowYouTube
	// flowYouTubeGoogle is the Add YouTube dialog with the Google account chosen, which opens
	// once the secrets store its client and sign-in go to is open.
	flowYouTubeGoogle
	// flowEdit is the Edit dialog of the source the flow's key names.
	flowEdit
	// flowEditYouTubeGoogle is the Edit dialog of the YouTube source the flow's key names with
	// its Google account row checked, which opens once the secrets store a new Google account
	// goes to is open.
	flowEditYouTubeGoogle
	// flowSoundCloud is the Add SoundCloud dialog, which opens once the secrets store its app
	// and sign-in go to is open.
	flowSoundCloud
)

// keepSecretsFile hands the terminal to the passphrase prompt of the secrets file, then takes it
// back. The prompt keeps credentials in the file once it opens.
//
// Parameters:
//   - flow: the flow that opens next.
//   - picked: whether the user picked the file in the No keyring available dialog.
//
// Returns:
//   - tea.Cmd: the prompt, which delivers a secretsKeptMsg.
func (m *Model) keepSecretsFile(flow serverFlow, picked bool) tea.Cmd {
	prompt := newSecretsPrompt(m.ctx, m.opts.Secrets.KeepSecretsFile)

	return tea.Exec(prompt, func(err error) tea.Msg {
		return secretsKeptMsg{err: err, flow: flow, picked: picked}
	})
}

// landKeyringPick carries out the No keyring available dialog's choice: the secrets file asks
// for its passphrase on the terminal, a retry checks the keyring again, and a skip opens
// nothing, so the server stays disconnected.
//
// Parameters:
//   - msg: the choice.
//
// Returns:
//   - tea.Cmd: the prompt or the check, or nil.
func (m *Model) landKeyringPick(msg *keyringPickedMsg) tea.Cmd {
	switch msg.choice {
	case keyringFileControl:
		return m.keepSecretsFile(msg.flow, true)
	case keyringRetryControl:
		return m.withSecretsChoosing(msg.flow, keyringRetryControl)
	default:
		return nil
	}
}

// landSecretsChecked opens the flow that waited for the secrets store. A keyring that cannot be
// reached opens the No keyring available dialog in its place, and a secrets file that is
// locked, or not there yet, asks for its passphrase on the terminal first. Any other failure is
// logged, and the flow opens to say why it cannot keep credentials.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command the flow or the prompt starts, or nil.
func (m *Model) landSecretsChecked(msg *secretsCheckedMsg) tea.Cmd {
	switch {
	case msg.err == nil:
		return m.openServerFlow(msg.flow)
	case errors.Is(msg.err, secrets.ErrUnavailable):
		m.openDialog(newKeyringDialog(msg.flow, msg.choice, keyringWordsFor(runtime.GOOS)))

		return nil
	case errors.Is(msg.err, secrets.ErrLocked), errors.Is(msg.err, secrets.ErrNoFile):
		return m.keepSecretsFile(msg.flow, false)
	default:
		m.log.Warn().Err(msg.err).Msg("the secrets store did not open")

		return m.openServerFlow(msg.flow)
	}
}

// landSecretsKept opens the flow that waited for the secrets file once it opened, and reads the
// cards' details again, since credentials now go to the file. A file the user picked that did
// not open brings the No keyring available dialog back to say why. Any other failure is logged,
// and the flow opens to say the file is locked.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command the flow starts and the read of the details, or nil.
func (m *Model) landSecretsKept(msg *secretsKeptMsg) tea.Cmd {
	if msg.err == nil {
		return tea.Batch(m.openServerFlow(msg.flow), m.view.sources.open())
	}

	m.log.Warn().Err(msg.err).Msg("could not keep credentials in the secrets file")

	if msg.picked {
		ask := newKeyringDialog(msg.flow, keyringFileControl, keyringWordsFor(runtime.GOOS))

		ask.status = status.Failed(msg.err)

		m.openDialog(ask)

		return nil
	}

	return m.openServerFlow(msg.flow)
}

// openServerFlow opens a flow that keeps credentials.
//
// Parameters:
//   - flow: the flow.
//
// Returns:
//   - tea.Cmd: the command the flow starts as it opens, or nil.
func (m *Model) openServerFlow(flow serverFlow) tea.Cmd {
	switch flow.kind {
	case flowNavidrome:
		m.openAddSource()
	case flowJellyfin:
		m.openJellyfin()
	case flowPlex:
		return m.openPlex()
	case flowSignIn:
		return m.openSignIn(flow.key)
	case flowScrobbleLink, flowScrobbleUnlink:
		m.openScrobbleFlow(flow)
	case flowYouTube, flowYouTubeGoogle, flowEditYouTubeGoogle:
		return m.openYouTubeFlow(flow)
	case flowEdit:
		return m.openEditFlow(flow.key)
	case flowSoundCloud:
		m.openSoundCloud()
	default:
		// Every flow is listed above.
	}

	return nil
}

// openYouTubeFlow opens a YouTube dialog that waited for the secrets store: Add YouTube, with
// the Google account row checked and what its form held before for flowYouTubeGoogle, or the
// Edit dialog of the source the flow's key names with the Google account row checked.
//
// Parameters:
//   - flow: the flow, flowYouTube, flowYouTubeGoogle or flowEditYouTubeGoogle.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
func (m *Model) openYouTubeFlow(flow serverFlow) tea.Cmd {
	switch flow.kind {
	case flowYouTubeGoogle:
		return m.openYouTubeAgain(flow.form)
	case flowEditYouTubeGoogle:
		return m.openYouTubeEditGoogle(flow.key)
	default:
		return m.openYouTube(youtube.ModeNone)
	}
}

// openScrobbleFlow opens the dialog that links the scrobbling service a flow names, or the one
// that asks before it is unlinked.
//
// Parameters:
//   - flow: the flow, flowScrobbleLink or flowScrobbleUnlink.
func (m *Model) openScrobbleFlow(flow serverFlow) {
	if flow.kind == flowScrobbleUnlink {
		m.openScrobbleUnlink(flow.key)

		return
	}

	m.openScrobbleLink(flow.key)
}

// secretsOutcome takes in the messages of the secrets store's checks and of the No keyring
// available dialog.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was one of them.
func (m *Model) secretsOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case secretsCheckedMsg:
		return m.landSecretsChecked(&msg), true
	case secretsKeptMsg:
		return m.landSecretsKept(&msg), true
	case keyringPickedMsg:
		return m.landKeyringPick(&msg), true
	default:
		return m.themeOutcome(msg)
	}
}

// withSecrets opens a flow that keeps credentials once the secrets store is open, so the user
// types no password into a dialog whose credentials have nowhere to go. A model with nothing to
// open the store with opens the flow at once.
//
// Parameters:
//   - flow: the flow.
//
// Returns:
//   - tea.Cmd: the check, which delivers a secretsCheckedMsg, or the command the flow starts.
func (m *Model) withSecrets(flow serverFlow) tea.Cmd {
	return m.withSecretsChoosing(flow, keyringFileControl)
}

// withSecretsChoosing opens a flow once the secrets store is open, as withSecrets does, with the
// choice the No keyring available dialog opens with when the keyring cannot be reached. A hidden
// theme editor with unsaved edits refuses the flow before the store is asked, so no passphrase
// prompt takes the terminal for a dialog that cannot open.
//
// Parameters:
//   - flow: the flow.
//   - choice: the dialog's choice.
//
// Returns:
//   - tea.Cmd: the check, which delivers a secretsCheckedMsg, the command the flow starts, or nil
//     for a refused flow.
func (m *Model) withSecretsChoosing(flow serverFlow, choice int) tea.Cmd {
	if m.refuseFlow() {
		return nil
	}

	keeper := m.opts.Secrets
	if keeper == nil {
		return m.openServerFlow(flow)
	}

	return m.run(func(ctx context.Context) tea.Msg {
		return secretsCheckedMsg{err: keeper.CheckSecrets(ctx), flow: flow, choice: choice}
	})
}
