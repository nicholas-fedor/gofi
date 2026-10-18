// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
)

// jellyfinDeps returns what the Jellyfin dialogs call: the model's Jellyfin servers, which add
// and edit them, the model's lifetime their waits derive from, and how the model runs their calls.
//
// Returns:
//   - jellyfindialog.Deps: the dependencies.
func (m *Model) jellyfinDeps() jellyfindialog.Deps {
	return jellyfindialog.Deps{Parent: m.ctx, Adder: m.opts.Jellyfin, Editor: m.opts.Jellyfin, Run: m.run}
}

// openJellyfin opens the Add Jellyfin dialog, unless the model has nothing to add Jellyfin
// servers with.
func (m *Model) openJellyfin() {
	if m.opts.Jellyfin == nil {
		return
	}

	m.openDialog(jellyfindialog.New(m.jellyfinDeps()))
}

// openJellyfinEdit opens the Edit dialog of a Jellyfin server, unless the model has nothing to
// edit it with.
//
// Parameters:
//   - src: the server, with its address and user.
func (m *Model) openJellyfinEdit(src *signin.Source) {
	if m.opts.Jellyfin == nil {
		return
	}

	m.openDialog(jellyfindialog.NewEdit(m.jellyfinDeps(), src))
}

// openJellyfinSignIn opens the dialog that signs in to a Jellyfin server again with Quick
// Connect, unless the model has nothing to sign in with.
//
// Parameters:
//   - src: the server, with its address and user.
func (m *Model) openJellyfinSignIn(src *signin.Source) {
	if m.opts.Jellyfin == nil {
		return
	}

	m.openDialog(jellyfindialog.NewSignIn(m.jellyfinDeps(), src))
}
