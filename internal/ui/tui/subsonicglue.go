// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"
)

// openAddSource opens the Add Navidrome / Subsonic dialog, the add source flow, unless the
// model has nothing to add servers with.
func (m *Model) openAddSource() {
	if m.opts.SignIn == nil {
		return
	}

	m.openDialog(subsonicdialog.New(m.subsonicDeps()))
}

// openSubsonicEdit opens the Edit dialog of a Subsonic server, unless the model has nothing to
// edit it with.
//
// Parameters:
//   - src: the server, with its address and user.
func (m *Model) openSubsonicEdit(src *signin.Source) {
	if m.opts.Subsonic == nil {
		return
	}

	m.openDialog(subsonicdialog.NewEdit(m.subsonicDeps(), src))
}

// openSubsonicSignIn opens the dialog that signs in to a Subsonic server again, unless the model
// has nothing to sign in with.
//
// Parameters:
//   - src: the server, with its address and user.
func (m *Model) openSubsonicSignIn(src *signin.Source) {
	if m.opts.SignIn == nil {
		return
	}

	m.openDialog(subsonicdialog.NewSignIn(m.subsonicDeps(), src))
}

// subsonicDeps returns what the Subsonic dialogs call: the model's sign-in, which adds the servers
// and signs in to them again, its Subsonic servers, which edits them, and how the model runs
// their calls.
//
// Returns:
//   - subsonicdialog.Deps: the dependencies.
func (m *Model) subsonicDeps() subsonicdialog.Deps {
	return subsonicdialog.Deps{Adder: m.opts.SignIn, Editor: m.opts.Subsonic, Run: m.run}
}
