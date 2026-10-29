// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

// Copy the source dialogs share, from the flow boards and in their voice. The source dialogs are
// those that add or edit a source and those that sign in to one again.
const (
	// AddSourceCopy is the button that adds a source.
	AddSourceCopy = "Add source"
	// SignInCopy is the button that signs in to a source again.
	SignInCopy = "Sign in"
	// TestCopy is the button that tests a login.
	TestCopy = "Test"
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
	// OpenCopy starts the line that names the page to visit.
	OpenCopy = "Open "
	// GoToCopy starts the line that names Google's device page, the page to visit.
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

// NoCount stands for an album count a server did not give.
const NoCount = -1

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
