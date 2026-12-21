// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Copy the source dialogs share, from the flow boards and in their voice. The source dialogs are
// those that add or edit a source and those that sign in to one again.
const (
	// ServerURLCopy labels a server's address.
	ServerURLCopy = "Server URL"
	// UsernameCopy labels an account's name.
	UsernameCopy = "Username"
	// PasswordCopy labels an account's password.
	PasswordCopy = "Password"
	// ClientIDCopy labels the client ID of the user's own app or OAuth client.
	ClientIDCopy = "Client ID"
	// ClientSecretCopy labels the client secret of the user's own app or OAuth client.
	ClientSecretCopy = "Client secret"
	// ClientIDWhat names the client ID in the status line of a field left empty.
	ClientIDWhat = "client ID"
	// ClientSecretWhat names the client secret in the status line of a field left empty.
	ClientSecretWhat = "client secret"
	// CopyLinkCopy is the button that copies the page to visit.
	CopyLinkCopy = "Copy link"
	// CopyCodeCopy is the button that copies the code to enter on that page.
	CopyCodeCopy = "Copy code"
	// OpenCopy starts the line that gives the page to visit.
	OpenCopy = "Open "
	// GoToCopy starts the line that gives Google's device page, with the page to visit after it.
	GoToCopy = "Go to "
	// SeeDoctorCopy ends a status line of yt-dlp that gofi doctor says more about.
	SeeDoctorCopy = "see gofi doctor"
	// WaitingCopy is the status line while a sign-in code waits for approval.
	WaitingCopy = "Waiting for approval"
	// EnterCopy ends the line above a code, after the page to visit.
	EnterCopy = " and enter:"
	// ExpiresCopy starts the countdown of a sign-in code, after WaitingCopy.
	ExpiresCopy = "expires in "
	// EditTitleCopy starts the title of a dialog that edits a source, before its name.
	EditTitleCopy = "Edit "
	// signInToCopy starts the title of a dialog that signs in to a source again.
	signInToCopy = "Sign in to "
)

// The outcomes identify the dialog that asked.
var (
	_ dialog.Outcome = (*ask.ServerAddedMsg)(nil)
	_ dialog.Outcome = (*ask.SourceEditedMsg)(nil)
	_ dialog.Outcome = (*ask.SourceRenamedMsg)(nil)
)

// Title returns the title of a dialog that signs in to a source again.
//
// Parameters:
//   - name: the source's name.
//
// Returns:
//   - string: the title, such as "Sign in to Navidrome".
func Title(name string) string {
	return signInToCopy + name
}
