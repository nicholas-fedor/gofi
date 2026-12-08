// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ask

import (
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Source is a source a dialog signs in to again or edits: its key and name, and the address, user
// and sign-in method its card knows.
type Source struct {
	// Key is the source's key, such as "subsonic:3".
	Key string
	// Name is what the sidebar calls the source, such as "Navidrome".
	Name string
	// URL is the server address, or "" for a source that has none.
	URL string
	// User is the account name on the server, or "" for an account that logs in with a key.
	User string
	// Method is the method the source signs in with, as its kind names it, or "" when the card does
	// not know it.
	Method string
}

// ServerAddedMsg delivers the outcome of adding a server, or of signing in to one again. A
// server added or signed in to changes the sources whether its dialog still shows or not.
type ServerAddedMsg struct {
	// Err is the failure, or nil when the server was added or signed in to.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Conn is the server's connection.
	Conn source.Connection
	// Albums is how many albums the server holds, or [NoCount] when it did not say.
	Albums int
	// Gen is the call's number in its dialog.
	Gen uint64
	// Relinked reports whether the user signed in to a server already added.
	Relinked bool
}

// SourceEditedMsg delivers the outcome of saving a source's edit. A source edited changes the
// sources whether its dialog still shows or not.
type SourceEditedMsg struct {
	// Err is the failure, or nil when the edit was saved.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Conn is the source's new connection.
	Conn source.Connection
	// Gen is the call's number in its dialog.
	Gen uint64
}

// SourceRenamedMsg delivers the outcome of renaming a source, which keeps its sign-in and its
// player. A source renamed changes the sources whether its dialog still shows or not.
type SourceRenamedMsg struct {
	// Err is the failure, or nil when the source was renamed.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Key is the source's key.
	Key string
	// Name is the source's name as the sidebar shows it under its new name.
	Name string
	// Gen is the call's number in its dialog.
	Gen uint64
}

// AgainMsg asks for the sign-in to a source again, as its card's Sign in button and the Link
// again button of its Edit dialog do.
type AgainMsg struct {
	// Key is the source's key.
	Key string
}

// LinkedMsg tells the TUI that a scrobbling service was linked. The Settings view then reads the
// links again.
type LinkedMsg struct{}

// NoCount stands for an album count a server did not give.
const NoCount = -1

// Call returns the dialog that asked for an add or a sign-in, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
//
//nolint:gocritic // Messages travel by value, and dialog.Claim asserts the value.
func (m ServerAddedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for the save of an edit, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
//
//nolint:gocritic // Messages travel by value, and dialog.Claim asserts the value.
func (m SourceEditedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for the rename, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m SourceRenamedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}
