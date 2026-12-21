// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// Copy of the Add Jellyfin dialog, from its boards and in their voice.
const (
	// jellyfinTitle is the dialog's title.
	jellyfinTitle = "Add Jellyfin"
	// quickConnectCodeCopy labels the code.
	quickConnectCodeCopy = "Quick Connect code"
	// jellyfinWaitingCopy is the status line while the code waits for approval.
	jellyfinWaitingCopy = "Waiting for approval in Jellyfin"
	// usePasswordCopy switches to the password method.
	usePasswordCopy = "Use password"
	// quickConnectCopy switches back to Quick Connect.
	quickConnectCopy = "Quick Connect"
)

// Layout of the Add Jellyfin dialog, from its Quick Connect board.
const (
	// jellyfinWidth is the width of the dialog that adds or signs in to a server.
	jellyfinWidth = 60
	// jellyfinRows is how many fields the password method has, which gives both methods their
	// height.
	jellyfinRows = 3
	// quickCodeLabelRow is the row of the code's label.
	quickCodeLabelRow = 6
	// quickStatusRow is the row of the status line.
	quickStatusRow = 11
)

// jellyfin returns the declaration of the dialogs of a Jellyfin server. A sign-in takes its address
// and the Quick Connect code the user approves in Jellyfin, or its address, user, and password.
//
// Returns:
//   - Kind: the declaration.
func jellyfin() Kind {
	return Kind{
		Name: accounts.KindJellyfin, Label: "", Intro: nil,
		Title: jellyfinTitle, Action: "", Busy: "", LinkedAs: "", Relink: "", Width: jellyfinWidth, Rows: jellyfinRows,
		Header: nil, Failures: nil, TitlesSignIn: false, EnterActs: false, Decl: undeclared(accounts.KindJellyfin),
		NewForm: nil,
		Methods: []Method{
			{
				Name: signin.MethodQuickConnect, Switch: usePasswordCopy, BesideTest: false,
				Fields: []Field{fieldURL()}, Paste: nil, Page: nil,
				Code: &Code{
					Label: quickConnectCodeCopy, Waiting: jellyfinWaitingCopy, LabelRow: quickCodeLabelRow,
					StatusRow: quickStatusRow, Link: "", Choose: "", Intro: "", Padding: 0,
				},
			},
			{
				Name: signin.MethodPassword, Switch: quickConnectCopy, BesideTest: false, Code: nil,
				Paste: nil, Page: nil,
				Fields: []Field{fieldURL(), fieldUser(), fieldPassword()},
			},
		},
	}
}
