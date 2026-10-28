// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
)

// openAccountAdd opens the dialog that adds a source of kind, the add source flow, unless the
// model has nothing to add sources with.
//
// Parameters:
//   - kind: the kind.
func (m *Model) openAccountAdd(kind accountdialog.Kind) {
	if m.opts.SignIn == nil {
		return
	}

	m.openDialog(accountdialog.New(m.accountDeps(), kind))
}

// openAccountEdit opens the Edit dialog of a source of kind, unless the model has nothing to
// edit it with.
//
// Parameters:
//   - kind: the kind.
//   - src: the source, with its address and user.
func (m *Model) openAccountEdit(kind accountdialog.Kind, src *signin.Source) {
	if m.opts.SignIn == nil {
		return
	}

	m.openDialog(accountdialog.NewEdit(m.accountDeps(), kind, src))
}

// openAccountSignIn opens the dialog that signs in to a source of kind again, unless the model
// has nothing to sign in with.
//
// Parameters:
//   - kind: the kind.
//   - src: the source, with its address and user.
func (m *Model) openAccountSignIn(kind accountdialog.Kind, src *signin.Source) {
	if m.opts.SignIn == nil {
		return
	}

	m.openDialog(accountdialog.NewSignIn(m.accountDeps(), kind, src))
}

// accountDeps returns what the account dialog calls: the model's sign-in, which adds the
// sources, signs in to them again and edits them, the model's lifetime the waits for a code
// derive from, and how the model runs their calls.
//
// Returns:
//   - accountdialog.Deps: the dependencies.
func (m *Model) accountDeps() accountdialog.Deps {
	return accountdialog.Deps{Parent: m.ctx, Accounts: m.opts.SignIn, Run: m.run}
}
