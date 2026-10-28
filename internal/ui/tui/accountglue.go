// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
)

// openAccountAdd opens the dialog that adds a source of kind, the add source flow, unless the
// model has nothing to add sources with.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - tea.Cmd: what the dialog starts as it opens, such as the call for a code, or nil.
func (m *Model) openAccountAdd(kind accountdialog.Kind) tea.Cmd {
	if m.opts.SignIn == nil {
		return nil
	}

	return m.openAccount(accountdialog.New(m.accountDeps(), kind))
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
//
// Returns:
//   - tea.Cmd: what the dialog starts as it opens, such as the call for a code, or nil.
func (m *Model) openAccountSignIn(kind accountdialog.Kind, src *signin.Source) tea.Cmd {
	if m.opts.SignIn == nil {
		return nil
	}

	return m.openAccount(accountdialog.NewSignIn(m.accountDeps(), kind, src))
}

// openAccount opens an account dialog, then starts what it starts as it opens.
//
// Parameters:
//   - dlg: the dialog.
//
// Returns:
//   - tea.Cmd: what the dialog starts, or nil when it did not open.
func (m *Model) openAccount(dlg *accountdialog.Dialog) tea.Cmd {
	if !m.openDialog(dlg) {
		return nil
	}

	return dlg.Open()
}

// accountDeps returns what the account dialog calls: the model's sign-in, which adds the
// sources, signs in to them again and edits them, the model's lifetime the waits for a code
// derive from, how the model runs their calls, and the clock a code's countdown counts with.
//
// Returns:
//   - accountdialog.Deps: the dependencies.
func (m *Model) accountDeps() accountdialog.Deps {
	return accountdialog.Deps{Parent: m.ctx, Accounts: m.opts.SignIn, Run: m.run, Now: m.view.now}
}
