// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// accountAddMsg asks for the dialog that adds a source of a kind, once the secrets store is open.
type accountAddMsg struct {
	// kind is the kind.
	kind accountdialog.Kind
}

// accountSignInMsg asks for the dialog that signs in to a source again, once the secrets store is
// open.
type accountSignInMsg struct {
	// key is the source's key.
	key string
}

// accountEditMsg asks for the Edit dialog of a source whose edit opens the secrets store first.
type accountEditMsg struct {
	// key is the source's key.
	key string
}

// accountReopenMsg asks for the account dialog that handed over to the secrets store again.
type accountReopenMsg struct {
	// ask is the dialog's hand-off.
	ask accountdialog.SecretsMsg
}

// sourceAsk opens the account dialog the Sources view asks for: the add flow of the kind its add
// source menu picked, the sign-in flow of a server, or the edit of a source.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the flow or dialog starts as it opens, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) sourceAsk(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case sourcesview.AddMsg:
		return m.openAddFlow(msg.Kind), true
	case signin.AgainMsg:
		return tuiview.Ask(tuiview.SecretsMsg{Then: accountSignInMsg{key: msg.Key}, Err: nil}), true
	case sourcesview.EditAskMsg:
		return m.openEdit(msg.Key), true
	case accountAddMsg:
		return m.openAccountAdd(msg.kind), true
	case accountSignInMsg:
		return m.openSignIn(msg.key), true
	case accountEditMsg:
		return m.openEditFlow(msg.key), true
	case accountReopenMsg:
		return m.reopenAccount(&msg.ask), true
	default:
		return nil, false
	}
}

// addAccount returns the ask that opens the dialog adding a source of a kind once the secrets store
// is open.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - tea.Cmd: the secrets gate's ask.
func addAccount(kind accountdialog.Kind) tea.Cmd {
	return tuiview.Ask(tuiview.SecretsMsg{Then: accountAddMsg{kind: kind}, Err: nil})
}

// openAccountAdd opens the add source flow, the dialog that adds a source of kind. It opens nothing
// when the model has nothing to add sources of the kind with.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - tea.Cmd: what the dialog starts as it opens, such as the call for a code, or nil.
func (m *Model) openAccountAdd(kind accountdialog.Kind) tea.Cmd {
	deps := m.accountDeps()
	if !deps.Serves(&kind) {
		return nil
	}

	return m.openAccount(accountdialog.New(deps, kind))
}

// openAccountEdit opens the Edit dialog of a source of kind, unless the model has nothing to
// edit it with.
//
// Parameters:
//   - kind: the kind.
//   - src: the source, with its address and user.
//
// Returns:
//   - tea.Cmd: what the dialog starts as it opens, such as the check of yt-dlp, or nil.
func (m *Model) openAccountEdit(kind accountdialog.Kind, src *signin.Source) tea.Cmd {
	deps := m.accountDeps()
	if !deps.Serves(&kind) {
		return nil
	}

	return m.openAccount(accountdialog.NewEdit(deps, kind, src))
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

// landAccountSecrets takes a call of an account dialog whose secrets store did not answer or is
// locked. It hands the call to the flow that opens the store, with the secrets file chosen. Once
// the store opens, the flow opens the dialog again.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the command the flow starts.
func (m *Model) landAccountSecrets(msg *accountdialog.SecretsMsg) tea.Cmd {
	ask := *msg

	return tuiview.Ask(tuiview.SecretsMsg{Then: accountReopenMsg{ask: ask}, Err: msg.Err})
}

// reopenAccount opens again the account dialog that handed over to the secrets store, as
// [accountdialog.Reopen] opens it. The Sources view's cards fill in the source it signed in to
// again or edited. A source the model has stopped listing opens nothing.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: what the dialog starts as it opens, or nil.
func (m *Model) reopenAccount(msg *accountdialog.SecretsMsg) tea.Cmd {
	var shown *signin.Source

	if msg.Key != "" {
		src, ok := m.lineup.ByKey(msg.Key)
		if !ok {
			return nil
		}

		shown = signinSource(&src, m.view.sources.Server(msg.Key))
	}

	return m.openAccount(accountdialog.Reopen(m.accountDeps(), msg, shown))
}

// accountDeps returns what the account dialog calls. The model's sign-in adds the sources. It also
// signs in to them again and edits them. The Sources view's cards say how a YouTube source reaches
// its account. The YouTube tools check yt-dlp and find the browsers. The waits for a code derive
// from the model's lifetime. The model runs the calls, and its clock counts a code's countdown.
//
// Returns:
//   - accountdialog.Deps: the dependencies.
func (m *Model) accountDeps() accountdialog.Deps {
	return accountdialog.Deps{
		Parent: m.ctx, Accounts: m.opts.SignIn, Logins: m.view.sources.YouTubeLogin, Tools: m.opts.YouTube,
		Run: m.run, Now: m.view.now,
	}
}
