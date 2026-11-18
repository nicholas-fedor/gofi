// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Copy of the Link Plex dialogs, from their boards and in their voice.
const (
	// plexTitle is the dialog's title.
	plexTitle = "Link Plex"
	// chooseServerCopy heads the account's servers.
	chooseServerCopy = "Choose a server:"
	// linkAgainCopy is the button of an edit that links the server again through plex.tv.
	linkAgainCopy = "Link again"
)

// Plex returns the declaration of the dialogs of a Plex server.
//
// The user enters its code at the page Plex declares, and the code shows alone with its countdown.
// Then the account's servers show to choose from when it owns several. Its edit renames the server,
// and Link again signs in to it again.
//
// Returns:
//   - Kind: the declaration.
func Plex() Kind {
	return Kind{
		Name: accounts.KindPlex, Label: "", Intro: nil,
		Title: plexTitle, Action: "", Busy: "", LinkedAs: "", Relink: linkAgainCopy, Width: signindialog.CodeWidth,
		Rows:   0,
		Header: nil, Failures: nil, TitlesSignIn: false, EnterActs: false, Decl: undeclared(accounts.KindPlex),
		NewForm: nil,
		Methods: []Method{{
			Name: signin.MethodCode, Switch: "", BesideTest: false, Fields: nil, Paste: nil, Page: nil,
			Code: &Code{
				Label: "", Waiting: signindialog.WaitingCopy, LabelRow: signindialog.CodeRow - 1,
				StatusRow: signindialog.CodeStatusRow, Link: "", Choose: chooseServerCopy,
				Intro: signindialog.OpenCopy, Padding: 0,
			},
		}},
	}
}
