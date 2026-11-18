// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Parent is the context the wait derives from.
	Parent context.Context //nolint:containedctx // The dialog's wait derives from the TUI's lifetime.
	// Linker starts the sign-in and waits for it.
	Linker link.Linker
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog is the Link Last.fm dialog, which the account dialog runs. It asks for the user's own API
// key and shared secret, masked. Then it shows the page where the user allows gofi while the
// sign-in waits for it. Last, it shows the account it linked. The API account leaves its fields as
// the sign-in starts. It stays inside the sign-in's flow until the sign-in is stored or the dialog
// closes. The wait stops when the dialog closes.
type Dialog = account.Dialog

// Copy of the Link Last.fm dialog, from its boards.
const (
	// title is the dialog's title.
	title = "Link Last.fm"
	// accountLeadCopy comes before the page that creates an API account.
	accountLeadCopy = "Create an API account at "
	// accountPageCopy is the page that creates an API account.
	accountPageCopy = "last.fm/api/account/create"
	// apiKeyCopy labels the API key, and names it in the status line of a field left empty.
	apiKeyCopy = "API key"
	// sharedSecretCopy labels the shared secret.
	sharedSecretCopy = "Shared secret"
	// sharedSecretWhatCopy names the shared secret in the status line of a field left empty.
	sharedSecretWhatCopy = "shared secret"
	// authPageCopy is the page where the user allows gofi, as the line shows it.
	authPageCopy = "last.fm/api/auth"
	// allowCopy follows the page where the user allows gofi.
	allowCopy = " and allow gofi to scrobble."
	// linkedAsTitleCopy comes before the account linked.
	linkedAsTitleCopy = "Linked as "
	// wrongAPIAccountCopy is the status line of a refused API account.
	wrongAPIAccountCopy = "Wrong API key or shared secret"
	// notAllowedCopy is the status line of a sign-in the user did not allow in time.
	notAllowedCopy = "Last.fm did not allow gofi in time"
)

// New returns the dialog with empty fields and the focus on the API key. Its Continue starts the
// sign-in, and a refused API account goes back to the form to say why, with its fields empty
// again. The page where the user allows gofi then shows while the sign-in waits, with Copy link.
// The account linked shows with Done, and the Settings view reads the links again.
//
// Parameters:
//   - deps: the linker that starts the sign-in and waits for it, the context the wait derives
//     from, and how its calls run.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	return account.New(account.Deps{
		Parent: deps.Parent, Accounts: nil, Logins: nil, Tools: nil,
		Target: link.Target(deps.Linker, lastfm.NewService(lastfm.DefaultURL)), Listed: nil, Run: deps.Run,
		Now: nil,
	}, declared())
}

// declared returns the declaration of the Link Last.fm dialog: the line that names the page that
// creates an API account, the API key and the shared secret, masked, and Continue. The sign-in
// then waits for the user to allow gofi on Last.fm's page, and the dialog names the account it
// linked.
//
// Returns:
//   - kind.Kind: the declaration.
func declared() kind.Kind {
	return kind.Kind{
		Name: scrobble.Lastfm, Label: "", Title: title, Action: box.ContinueCopy, Busy: "",
		LinkedAs: linkedAsTitleCopy, Relink: "", Width: signin.LinkWidth, Rows: 0, TitlesSignIn: false,
		EnterActs: false,
		Header:    nil, Decl: nil, NewForm: nil,
		Intro: &kind.Intro{Lead: accountLeadCopy, Page: accountPageCopy, After: ""},
		Methods: []kind.Method{{
			Name: scrobble.MethodAPIAccount, Switch: "", BesideTest: false, Code: nil, Paste: nil,
			Page: &kind.Page{
				Page: authPageCopy, After: allowCopy,
				Failures: kind.Failures{
					{Is: lastfm.ErrNotAllowed, Text: notAllowedCopy, Keeps: false},
					{Is: context.DeadlineExceeded, Text: notAllowedCopy, Keeps: false},
				},
			},
			Fields: []kind.Field{
				{
					Name: scrobble.FieldAPIKey, Label: apiKeyCopy, What: apiKeyCopy, Secret: false, Visible: false,
					Address: false,
					Value:   "", Width: 0, Beside: false,
				},
				{
					Name: scrobble.FieldSharedSecret, Label: sharedSecretCopy, What: sharedSecretWhatCopy,
					Secret: false, Visible: false, Address: false,
					Value: "", Width: 0, Beside: false,
				},
			},
		}},
		Failures: kind.Failures{{Is: lastfm.ErrSignIn, Text: wrongAPIAccountCopy, Keeps: false}},
	}
}
