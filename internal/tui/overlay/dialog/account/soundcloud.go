// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Copy of the SoundCloud dialogs. The boards show the title, the form's lines and the wait's.
// The status lines of a failure show on no board.
const (
	// soundCloudTitle is the dialog's title.
	soundCloudTitle = "Add SoundCloud"
	// appCopy says where the user's app comes from.
	appCopy = "Your own app from soundcloud.com/you/apps."
	// redirectLabelCopy comes before the redirect address to register with the app.
	redirectLabelCopy = "Redirect URI "
	// authorizeCopy is the page where the user allows gofi, as the wait shows it.
	authorizeCopy = "secure.soundcloud.com/authorize"
	// allowCopy follows the page where the user allows gofi.
	allowCopy = " and allow gofi."
	// soundCloudPasteCopy labels the field the browser's address is pasted in.
	soundCloudPasteCopy = "Or paste the address your browser opened"
	// notRedirectCopy is the status line of a pasted address that is not the redirect address.
	notRedirectCopy = "That is not the redirect address"
	// otherSignInCopy is the status line of a pasted address of another sign-in, or with no code.
	otherSignInCopy = "That address is not from this sign-in"
	// deniedCopy is the status line of a sign-in the user refused on SoundCloud.
	deniedCopy = "The SoundCloud account denied access"
	// wrongAppCopy is the status line of an app SoundCloud refuses.
	wrongAppCopy = "Wrong client ID or client secret"
	// codeRefusedCopy is the status line of a code SoundCloud refuses.
	codeRefusedCopy = "SoundCloud refused the code · check the redirect URI"
	// limitedCopy is the status line of an app SoundCloud is limiting.
	limitedCopy = "SoundCloud is limiting this app for now"
)

// soundCloudWidth is the width of the dialog that adds or signs in to a SoundCloud source,
// borders included.
const soundCloudWidth = 64

// SoundCloud returns the declaration of the dialogs of a SoundCloud source. Its form asks for the
// user's own app, its client ID and its client secret, below the redirect address to register
// with it. Then it waits for the user to allow gofi on SoundCloud. The browser coming back
// approves the sign-in, as does the address it ended on, pasted by hand. Its edit renames the
// source, which keeps its sign-in.
//
// Returns:
//   - Kind: the declaration.
func SoundCloud() Kind {
	return Kind{
		Name: accounts.KindSoundCloud, Label: sourcecard.KindLabel(accounts.KindSoundCloud),
		Title: soundCloudTitle, Relink: "", Width: soundCloudWidth, Rows: 0,
		UserSignsIn: false, Renames: true, TitlesSignIn: false, StoreOnSignIn: false, newForm: nil,
		Header: &Header{Note: appCopy, Label: redirectLabelCopy, Value: soundcloudkind.RedirectURI},
		Methods: []Method{{
			Name: signin.MethodApp, Switch: "", BesideTest: false, Code: nil,
			Paste:  &Paste{Page: authorizeCopy, After: allowCopy, Label: soundCloudPasteCopy},
			Fields: []Field{fieldClientID(), fieldClientSecret()},
		}},
		Failures: []Failure{
			{Is: soundcloudkind.ErrNotRedirect, Text: notRedirectCopy, Keeps: true},
			{Is: soundcloudkind.ErrState, Text: otherSignInCopy, Keeps: true},
			{Is: soundcloudkind.ErrNoCode, Text: otherSignInCopy, Keeps: true},
			{Is: soundcloudkind.ErrDenied, Text: deniedCopy, Keeps: false},
			{Is: soundcloudkind.ErrInvalidClient, Text: wrongAppCopy, Keeps: false},
			{Is: soundcloudkind.ErrCodeRefused, Text: codeRefusedCopy, Keeps: false},
			{Is: soundcloudkind.ErrRateLimited, Text: limitedCopy, Keeps: false},
		},
	}
}

// fieldClientID returns the client ID field of the user's own app.
//
// Returns:
//   - Field: the field.
func fieldClientID() Field {
	return Field{
		Name: signin.FieldClientID, Label: signindialog.ClientIDCopy, What: signindialog.ClientIDWhat,
		Secret: true, Visible: true, Address: false, EditRequired: false, Kept: false,
	}
}

// fieldClientSecret returns the client secret field of the user's own app, masked.
//
// Returns:
//   - Field: the field.
func fieldClientSecret() Field {
	return Field{
		Name: signin.FieldClientSecret, Label: signindialog.ClientSecretCopy,
		What: signindialog.ClientSecretWhat, Secret: true, Visible: false, Address: false, EditRequired: false,
		Kept: false,
	}
}
