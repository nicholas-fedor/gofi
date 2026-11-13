// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// opensMsg asks for an account dialog once the secrets store is open.
type opensMsg struct {
	// src is the source an edit or a sign-in opens on, or nil for an add.
	src *ask.Source
	// kind declares the dialog.
	kind Kind
	// mode is what the dialog does.
	mode mode
}

// reopensMsg asks for the account dialog that handed over to the secrets store again, once the
// store is open.
type reopensMsg struct {
	// ask is the dialog's hand-off.
	ask SecretsMsg
}

// Spec returns the spec of the account dialog, which adds a source of a kind, signs in to one
// again or edits one, as a view asks. A dialog whose credentials need the secrets store opens once
// the store is open: every sign-in again, and the adds and edits whose kind says so. A dialog that
// hands over to the store opens again once the store opens, with what its form held, unless gofi
// stopped listing its source meanwhile. A kind gofi has nothing to sign in to opens nothing.
//
// Parameters:
//   - base: what the dialog calls, but for the context, the runner and the clock, which come from
//     the runtime.
//
// Returns:
//   - panel.DialogSpec: the spec.
func Spec(base Deps) panel.DialogSpec {
	return panel.DialogSpec{
		Open: func(rt *view.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			deps := base

			deps.Parent, deps.Run, deps.Now = rt.Ctx, rt.Run, rt.Now

			return opened(&deps, msg)
		},
		Land: func(_ *view.Runtime, msg tea.Msg) (tea.Cmd, bool) {
			handOff, ok := msg.(SecretsMsg)
			if !ok {
				return nil, false
			}

			return ask.Ask(ask.SecretsMsg{Then: reopensMsg{ask: handOff}, Err: handOff.Err}), true
		},
	}
}

// opened answers a view's ask for an account dialog, as [Spec] describes.
//
// Parameters:
//   - deps: what the dialog calls.
//   - msg: the message.
//
// Returns:
//   - dialog.Dialog: the dialog, or nil.
//   - tea.Cmd: what the dialog starts as it opens, or the secrets gate's ask, or nil.
//   - bool: whether the message was such an ask.
//
//nolint:ireturn // A spec opens dialogs of many types, held as dialog.Dialog.
func opened(deps *Deps, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.AddSourceMsg:
		return deps.asked(msg.Kind, nil, modeAdd)
	case ask.EditSourceMsg:
		return deps.asked(msg.Kind, &msg.Source, modeEdit)
	case ask.SignInSourceMsg:
		return deps.asked(msg.Kind, &msg.Source, modeSignIn)
	case opensMsg:
		return deps.open(&msg)
	case reopensMsg:
		return deps.reopen(&msg.ask)
	default:
		return nil, nil, false
	}
}

// asked answers an ask for an account dialog of a kind: at once, or once the secrets store is open
// for a dialog whose credentials need it, as the kind declares.
//
// Parameters:
//   - name: the kind's name.
//   - src: the source an edit or a sign-in opens on, or nil for an add.
//   - mode: what the dialog does.
//
// Returns:
//   - dialog.Dialog: always nil, since the dialog opens from the ask that follows.
//   - tea.Cmd: the ask that opens the dialog, or the secrets gate's.
//   - bool: always true.
//
//nolint:ireturn // A spec opens dialogs of many types, held as dialog.Dialog.
func (d *Deps) asked(name string, src *ask.Source, mode mode) (dialog.Dialog, tea.Cmd, bool) {
	kind, ok := Named(name)
	if !ok {
		return nil, nil, true
	}

	kind = withDeclaration(d.Accounts, kind)

	opens := opensMsg{src: src, kind: kind, mode: mode}

	gated := mode == modeSignIn || (mode == modeAdd && kind.Decl.AddOpensStore()) ||
		(mode == modeEdit && kind.Decl.EditOpensStore())
	if gated {
		return nil, ask.Ask(ask.SecretsMsg{Then: opens, Err: nil}), true
	}

	return nil, ask.Ask(opens), true
}

// open opens the account dialog an ask names, unless gofi has nothing to sign in with.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - dialog.Dialog: the dialog, or nil.
//   - tea.Cmd: what the dialog starts as it opens, such as the call for a code, or nil.
//   - bool: always true.
//
//nolint:ireturn // A spec opens dialogs of many types, held as dialog.Dialog.
func (d *Deps) open(msg *opensMsg) (dialog.Dialog, tea.Cmd, bool) {
	var dlg *Dialog

	switch {
	case msg.mode == modeSignIn && d.Accounts != nil:
		dlg = NewSignIn(*d, msg.kind, msg.src)
	case msg.mode == modeSignIn, !d.Serves(&msg.kind):
		return nil, nil, true
	case msg.mode == modeEdit:
		dlg = NewEdit(*d, msg.kind, msg.src)
	default:
		dlg = New(*d, msg.kind)
	}

	opening := dlg.Open()

	return dlg, opening, true
}

// reopen opens the account dialog that handed over to the secrets store again, unless gofi has
// nothing to sign in with or stopped listing its source meanwhile.
//
// Parameters:
//   - handOff: the dialog's hand-off.
//
// Returns:
//   - dialog.Dialog: the dialog, or nil.
//   - tea.Cmd: what the dialog starts as it opens, or nil.
//   - bool: always true.
//
//nolint:ireturn // A spec opens dialogs of many types, held as dialog.Dialog.
func (d *Deps) reopen(handOff *SecretsMsg) (dialog.Dialog, tea.Cmd, bool) {
	gone := handOff.Key != "" && d.Listed != nil && !d.Listed(handOff.Key)
	if d.Accounts == nil || gone {
		return nil, nil, true
	}

	dlg := Reopen(*d, handOff, handOff.src)
	opening := dlg.Open()

	return dlg, opening, true
}
