// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// listenBrainzDeps is what the dialog calls outside itself.
type listenBrainzDeps struct {
	// Linker checks the token and stores it.
	Linker link.Linker
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// listenBrainzDialog is the Link ListenBrainz dialog, which the account dialog runs.
//
// It holds the user token, masked, and the outcome of the last link. It also holds the control in
// focus. The token stays in its field only until the link takes it.
type listenBrainzDialog = account.Dialog

// Copy of the Link ListenBrainz dialog, from its board.
const (
	// title is the dialog's title.
	title = "Link ListenBrainz"
	// leadCopy comes before the page that shows the token.
	leadCopy = "Copy your user token from "
	// pageCopy is the page that shows the token.
	pageCopy = "listenbrainz.org/settings"
	// userTokenCopy labels the token.
	userTokenCopy = "User token"
	// userTokenWhatCopy names the token in the status line of a field left empty.
	userTokenWhatCopy = "user token"
	// linkCopy is the button that links the service.
	linkCopy = "Link"
	// badTokenCopy is the status line of a token ListenBrainz refused.
	badTokenCopy = "ListenBrainz refused the token"
)

// newDialog returns the dialog with an empty token in focus. Its Link links ListenBrainz with the token,
// which the linker checks and stores. A linked service closes the dialog, and the Settings view
// reads the links again. A refused token says so in the dialog's own words.
//
// Parameters:
//   - deps: the linker that checks the token and stores it, and how its calls run.
//
// Returns:
//   - *listenBrainzDialog: the dialog.
func newDialog(deps listenBrainzDeps) *listenBrainzDialog {
	return account.New(account.Deps{
		Parent: nil, Accounts: nil, Logins: nil, Tools: nil,
		Target: link.Target(deps.Linker, listenbrainz.NewService(listenbrainz.DefaultURL)), Listed: nil,
		Run: deps.Run, Now: nil,
	}, declared())
}

// declared returns the declaration of the Link ListenBrainz dialog: the line that names the page
// that shows the token, the user token, masked, and Link.
//
// Returns:
//   - kind.Kind: the declaration.
func declared() kind.Kind {
	return kind.Kind{
		Name: scrobble.ListenBrainz, Label: "", Title: title, Action: linkCopy, Busy: "", LinkedAs: "", Relink: "",
		Width: signin.LinkWidth, Rows: 0, TitlesSignIn: false, EnterActs: false, Header: nil, Decl: nil, NewForm: nil,
		Intro: &kind.Intro{Lead: leadCopy, Page: pageCopy, After: ""},
		Methods: []kind.Method{{
			Name: scrobble.MethodToken, Switch: "", BesideTest: false, Code: nil, Paste: nil, Page: nil,
			Fields: []kind.Field{{
				Name: scrobble.FieldToken, Label: userTokenCopy, What: userTokenWhatCopy, Secret: false,
				Visible: false, Address: false,
				Value: "", Width: 0, Beside: false,
			}},
		}},
		Failures: []kind.Failure{{Is: listenbrainz.ErrBadToken, Text: badTokenCopy, Keeps: false}},
	}
}
