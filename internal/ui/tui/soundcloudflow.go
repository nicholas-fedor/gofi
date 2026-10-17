// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// landSoundCloud takes in the outcome of adding a SoundCloud source or signing in to one again.
// An added source joins the sources in display order, and a source signed in to again takes the
// old one's place, and either is tested at once, so its card shows whether it works. A failed
// add is logged, and its dialog says why. A wait the dialog stopped says nothing.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources, or nil when the add
//     failed.
func (m *Model) landSoundCloud(msg *soundcloudAddedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.err, context.Canceled):
		return nil
	case msg.err != nil:
		m.log.Warn().Err(msg.err).Msg("could not save the SoundCloud source")

		return nil
	case msg.relinked:
		return m.replaceSource(msg.src)
	default:
		return m.joinSource(msg.src)
	}
}

// landSoundCloudRename takes in the outcome of renaming a SoundCloud source: the source takes
// its old place in the sources under its new name, with its sign-in, and is tested at once. A
// failed rename is logged, and its dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the commands that test the source and list the sources again, or nil when the
//     rename failed.
func (m *Model) landSoundCloudRename(msg *soundcloudRenamedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not rename the SoundCloud source")

		return nil
	}

	return m.replaceSource(msg.src)
}

// landStrayStart stops listening for a SoundCloud sign-in that started for a dialog no longer
// open, so no listener outlives its dialog. The open dialog takes in its own.
//
// Parameters:
//   - msg: the outcome of the start.
func (m *Model) landStrayStart(msg *soundcloudStartedMsg) {
	if msg.link == nil || (msg.owner != nil && m.view.dialog == dialog.Dialog(msg.owner)) {
		return
	}

	_ = msg.link.Close()
}

// openSoundCloud opens the Add SoundCloud dialog, once the secrets store its app and sign-in go
// to is open, unless the model has nothing to add SoundCloud sources with.
func (m *Model) openSoundCloud() {
	if m.opts.SoundCloud == nil {
		return
	}

	m.openDialog(newSoundCloudDialog(m.ctx, m.opts.SoundCloud, m.run))
}

// openSoundCloudRename opens the Edit dialog of a SoundCloud source, which renames it, unless the
// model has nothing to rename it with.
//
// Parameters:
//   - src: the source.
func (m *Model) openSoundCloudRename(src *Source) {
	if m.opts.SoundCloud == nil {
		return
	}

	m.openDialog(newSoundCloudRename(m.opts.SoundCloud, m.run, src))
}

// openSoundCloudSignIn opens the dialog that signs in to a SoundCloud source again, which starts
// the sign-in with the app the source keeps as it opens, unless the model has nothing to sign in
// with.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the start, or nil.
func (m *Model) openSoundCloudSignIn(src *Source) tea.Cmd {
	if m.opts.SoundCloud == nil {
		return nil
	}

	open := newSoundCloudSignIn(m.ctx, m.opts.SoundCloud, m.run, src)
	if !m.openDialog(open) {
		return nil
	}

	return open.startAgain()
}

// soundcloudOutcome takes in the outcomes of the SoundCloud flows that change the sources whether
// their dialog still shows or not, and the starts of sign-ins whose dialog closed.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) soundcloudOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case soundcloudAddedMsg:
		return m.landSoundCloud(&msg), true
	case soundcloudRenamedMsg:
		return m.landSoundCloudRename(&msg), true
	case soundcloudStartedMsg:
		m.landStrayStart(&msg)

		return nil, true
	default:
		return nil, false
	}
}
