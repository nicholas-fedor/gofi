// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
)

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Parent is the context the waits for a code's approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Accounts signs in to the sources the dialog adds, and to the ones it signs in to again or
	// edits.
	Accounts call.Accounts
	// Logins reads how a YouTube source reaches its account, as its card says, and whether it
	// keeps a Google sign-in. The YouTube form an edit shows reads them. Logins is nil to read
	// none.
	Logins func(key string) (youtubelogin.Login, bool)
	// Tools checks yt-dlp and finds the browsers for the YouTube form, or is nil for a dialog that
	// shows no YouTube form.
	Tools *youtube.Tools
	// Target is what the dialog's calls act on for a kind that is no source, or nil for a source,
	// whose calls act on the accounts.
	Target *kind.Target
	// Listed reports whether gofi still lists the source with key, which a dialog that handed
	// over to the secrets store needs to open again. Listed is nil to list every source.
	Listed func(key string) bool
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Now reads the clock a code's countdown counts with. Only a code the service says expires
	// reads it.
	Now func() time.Time
}

// Ended is the end of a call the dialog's [kind.Target] made, which identifies the dialog that made
// it.
type Ended interface {
	dialog.Outcome
	// End returns the account the call linked, or "" for a call that links none, and the call's
	// failure, or nil.
	End() (string, error)
}

// secretsMsg asks for the secrets store a dialog's call needs to open, when the store did not
// answer or is locked.
//
// Once the store opens, it asks for the dialog to open again for its mode, with what was in its
// own form.
type secretsMsg struct {
	// Err is why the store did not open.
	Err error
	// held is what the dialog's own form held, or nil.
	held any
	// src is the source the dialog signed in to again or edited, as it opened on it, or nil for an
	// add.
	src *ask.Source
	// Key is the key of the source the dialog signed in to again or edited, or "" for an add.
	Key string
	// kind declares the dialog.
	kind kind.Kind
	// mode is what the dialog did.
	mode mode
}

// opensMsg asks for an account dialog once the secrets store is open.
type opensMsg struct {
	// src is the source an edit or a sign-in opens on, or nil for an add.
	src *ask.Source
	// kind declares the dialog.
	kind kind.Kind
	// mode is what the dialog does.
	mode mode
}

// reopensMsg asks for the account dialog that handed over to the secrets store again, once the
// store is open.
type reopensMsg struct {
	// ask is the dialog's hand-off.
	ask secretsMsg
}

// Spec returns the spec of the account dialog, which adds a source of a kind, signs in to one
// again or edits one, as a view asks. A dialog whose credentials need the secrets store opens once
// the store is open: every sign-in again, and the adds and edits whose kind says so. A dialog that
// hands over to the store opens again once the store opens, with what was in its form, unless gofi
// stopped listing its source meanwhile. A kind gofi has nothing to sign in to opens nothing.
//
// The sign-in of a start that ended after its dialog closed is closed.
//
// Parameters:
//   - base: what the dialog calls, but for the context, the runner and the clock, which come from
//     the runtime.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec(base Deps) dialog.Spec {
	return dialog.Spec{
		Stray: call.Stray,
		Open: func(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			deps := base

			deps.Parent, deps.Run, deps.Now = rt.Ctx, rt.Run, rt.Now

			return opened(&deps, msg)
		},
		Land: func(_ *dialog.Runtime, msg tea.Msg) (tea.Cmd, bool) {
			handOff, ok := msg.(secretsMsg)
			if !ok {
				return nil, false
			}

			return ask.Ask(ask.SecretsMsg{Then: reopensMsg{ask: handOff}, Err: handOff.Err}), true
		},
	}
}

// reopened returns the dialog that opens again after a hand-off to the secrets store, once the
// store opens.
//
// It is the dialog that asked, as it opens for its mode, with what was in its own form.
//
// Parameters:
//   - deps: the accounts the dialog calls, and how their calls run.
//   - msg: the ask.
//   - src: the source with the key in the ask, by key and name, with its address and user, or nil for
//     an add.
//
// Returns:
//   - *Dialog: the dialog.
func reopened(deps Deps, msg *secretsMsg, src *ask.Source) *Dialog {
	var dlg *Dialog

	switch msg.mode {
	case modeEdit:
		dlg = newEdit(deps, msg.kind, src)
	case modeSignIn:
		dlg = newSignIn(deps, msg.kind, src)
	default:
		dlg = New(deps, msg.kind)
	}

	if dlg.own != nil && msg.held != nil {
		dlg.own.Restore(msg.held)
	}

	return dlg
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
	named, ok := kind.Named(name)
	if !ok {
		return nil, nil, true
	}

	declared := kind.Declare(d.Accounts, named)

	opens := opensMsg{src: src, kind: declared, mode: mode}

	gated := mode == modeSignIn || (mode == modeAdd && declared.Decl.AddOpensStore()) ||
		(mode == modeEdit && declared.Decl.EditOpensStore())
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
		dlg = newSignIn(*d, msg.kind, msg.src)
	case msg.mode == modeSignIn, !d.serves(&msg.kind):
		return nil, nil, true
	case msg.mode == modeEdit:
		dlg = newEdit(*d, msg.kind, msg.src)
	default:
		dlg = New(*d, msg.kind)
	}

	opening := dlg.open()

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
func (d *Deps) reopen(handOff *secretsMsg) (dialog.Dialog, tea.Cmd, bool) {
	gone := handOff.Key != "" && d.Listed != nil && !d.Listed(handOff.Key)
	if d.Accounts == nil || gone {
		return nil, nil, true
	}

	dlg := reopened(*d, handOff, handOff.src)
	opening := dlg.open()

	return dlg, opening, true
}

// serves reports whether the dialogs that add and edit a source of kind can open. They need the
// accounts. A kind with a form of its own, as YouTube has, also needs the tools its form checks
// yt-dlp and finds the browsers with.
//
// Parameters:
//   - k: the kind.
//
// Returns:
//   - bool: whether the dialogs open.
func (d *Deps) serves(k *kind.Kind) bool {
	tooled := d.Tools != nil && d.Tools.Probe != nil && d.Tools.Browsers != nil

	return d.Accounts != nil && (k.NewForm == nil || tooled)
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
