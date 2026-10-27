// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/roster"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	soundclouddialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/soundcloud"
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
func (m *Model) landSoundCloud(msg *soundclouddialog.AddedMsg[source.Connection]) tea.Cmd {
	switch {
	case errors.Is(msg.Err, context.Canceled):
		return nil
	case msg.Err != nil:
		m.log.Warn().Err(msg.Err).Msg("could not save the SoundCloud source")

		return nil
	case msg.Relinked:
		return m.replaceSource(&msg.Source)
	default:
		return m.joinSource(&msg.Source)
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
//   - tea.Cmd: the commands that test the source and list the sources, or nil when the
//     rename failed or the source is no longer listed.
func (m *Model) landSoundCloudRename(msg *soundclouddialog.RenamedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not rename the SoundCloud source")

		return nil
	}

	src, ok := m.lineup.byKey(msg.Key)
	if !ok {
		return nil
	}

	src.Name = roster.SoundCloudName(msg.Account.Name)

	return m.replaceSource(&src)
}

// openSoundCloud opens the Add SoundCloud dialog, once the secrets store its app and sign-in go
// to is open, unless the model has nothing to add SoundCloud sources with.
func (m *Model) openSoundCloud() {
	if m.opts.SoundCloud == nil {
		return
	}

	m.openDialog(soundclouddialog.New(m.soundcloudDeps()))
}

// openSoundCloudRename opens the Edit dialog of a SoundCloud source, which renames it, unless the
// model has nothing to rename it with.
//
// Parameters:
//   - src: the source.
func (m *Model) openSoundCloudRename(src *source.Connection) {
	if m.opts.SoundCloud == nil {
		return
	}

	m.openDialog(soundclouddialog.NewRename(m.soundcloudDeps(), &signin.Source{
		Key: src.Key, Name: src.Name, URL: "", User: "",
	}))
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
func (m *Model) openSoundCloudSignIn(src *source.Connection) tea.Cmd {
	if m.opts.SoundCloud == nil {
		return nil
	}

	open := soundclouddialog.NewSignIn(m.soundcloudDeps(), &signin.Source{
		Key: src.Key, Name: src.Name, URL: "", User: "",
	})
	if !m.openDialog(open) {
		return nil
	}

	return open.Open()
}

// soundcloudDeps returns what the SoundCloud dialogs call: the model's SoundCloud adder, the
// model's lifetime their calls derive from, and how the model runs them.
//
// Returns:
//   - soundclouddialog.Deps[roster.Source]: the dependencies.
func (m *Model) soundcloudDeps() soundclouddialog.Deps[source.Connection] {
	return soundclouddialog.Deps[source.Connection]{
		Parent: m.ctx, Adder: m.opts.SoundCloud, Renamer: m.opts.SoundCloud, Run: m.run,
	}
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
	case soundclouddialog.AddedMsg[source.Connection]:
		return m.landSoundCloud(&msg), true
	case soundclouddialog.RenamedMsg:
		return m.landSoundCloudRename(&msg), true
	default:
		return nil, soundclouddialog.StopStrayStart(msg, m.view.dialog)
	}
}
