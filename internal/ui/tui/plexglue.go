// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
)

// openPlex opens the Link Plex dialog, which asks plex.tv for a code as it opens, unless the
// model has nothing to link Plex servers with.
//
// Returns:
//   - tea.Cmd: the call for the code, or nil.
func (m *Model) openPlex() tea.Cmd {
	if m.opts.SignIn == nil {
		return nil
	}

	return m.openPlexDialog(plexdialog.New(m.plexDeps()))
}

// openPlexDialog opens a Link Plex dialog, which asks plex.tv for a code as it opens.
//
// Parameters:
//   - link: the dialog.
//
// Returns:
//   - tea.Cmd: the call for the code, or nil when the dialog did not open.
func (m *Model) openPlexDialog(link *plexdialog.Dialog) tea.Cmd {
	if !m.openDialog(link) {
		return nil
	}

	return link.Open()
}

// openPlexEdit opens the Edit dialog of a Plex server, unless the model has nothing to rename it
// with.
//
// Parameters:
//   - src: the server.
func (m *Model) openPlexEdit(src *signin.Source) {
	if m.opts.SignIn == nil {
		return
	}

	m.openDialog(plexdialog.NewEdit(m.plexDeps(), src))
}

// openPlexSignIn opens the Link Plex dialog that links a Plex source again, unless the model has
// nothing to link with.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the call for the code, or nil.
func (m *Model) openPlexSignIn(src *signin.Source) tea.Cmd {
	if m.opts.SignIn == nil {
		return nil
	}

	return m.openPlexDialog(plexdialog.NewSignIn(m.plexDeps(), src))
}

// plexDeps returns what the Plex dialogs call: the model's sign-in, which links the servers, links
// them again and renames them, the model's lifetime their waits derive from, how the model runs
// their calls, and the clock the countdown counts with.
//
// Returns:
//   - plexdialog.Deps: the dependencies.
func (m *Model) plexDeps() plexdialog.Deps {
	return plexdialog.Deps{Parent: m.ctx, Accounts: m.opts.SignIn, Run: m.run, Now: m.view.now}
}
