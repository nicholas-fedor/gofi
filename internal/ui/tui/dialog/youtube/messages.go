// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Reopen is how the dialog opens again once the secrets store opens.
type Reopen int

// AddedMsg delivers the outcome of adding a YouTube source, of signing in to its Google account
// again, or of saving its edit. A source added, signed in to or edited changes the sources
// whether its dialog still shows or not.
type AddedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked.
	Owner any
	// Source is the source the TUI lists.
	Source source.Connection
	// Gen is the call's number.
	Gen uint64
	// Relinked reports whether the source was already added: signed in to again or edited.
	Relinked bool
}

// SecretsMsg asks for the secrets store the Google sign-in needs, which did not answer or is
// locked, to open, and for the dialog to open again as Reopen says once it does.
type SecretsMsg struct {
	// Err is why the store did not open.
	Err error
	// Form is what a new source's form held, but for the client secret, for ReopenAdd.
	Form *Form
	// Key is the key of the source signed in to again or edited, or "" for a new source.
	Key string
	// Reopen is how the dialog opens again.
	Reopen Reopen
}

// probedMsg delivers what the check of yt-dlp found.
type probedMsg struct {
	// owner is the dialog that asked.
	owner any
	// tools is what was found.
	tools ytdlp.Toolchain
}

// startedMsg delivers the outcome of starting a Google sign-in.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the sign-in, past its code, or nil.
	flow signin.Flow
	// owner is the dialog that asked.
	owner any
	// code is the code the user enters.
	code string
	// page is where the user enters the code, without its scheme.
	page string
	// left is how long the code stays valid.
	left time.Duration
	// gen is the call's number.
	gen uint64
}

// tickMsg moves the countdown of the code on by a second.
type tickMsg struct {
	// owner is the dialog whose countdown it is.
	owner any
	// gen is the wait's number.
	gen uint64
}

// browsersMsg delivers the browsers found on this computer, for the picker.
type browsersMsg struct {
	// err is why they could not be listed, or nil.
	err error
	// owner is the dialog that asked, which alone takes them.
	owner any
	// found are the browsers, the ones found first.
	found []browsers.Found
}

// clientMsg delivers the client ID an edited YouTube source keeps.
type clientMsg struct {
	// err is why it could not be read, or nil.
	err error
	// owner is the dialog that asked, which alone takes it.
	owner any
	// id is the client ID.
	id secrets.Secret
}

// The ways the dialog opens again once the secrets store opens.
const (
	// ReopenSignIn signs in to the source with Key again.
	ReopenSignIn Reopen = iota + 1
	// ReopenEdit opens the Edit dialog of the source with Key.
	ReopenEdit
	// ReopenEditGoogle opens the Edit dialog of the source with Key with its Google account row
	// checked.
	ReopenEditGoogle
	// ReopenAdd opens Add YouTube with its Google account row checked and the form as Form holds
	// it.
	ReopenAdd
)

// The outcomes of the dialog's calls name the dialog that asked.
var (
	_ dialog.Outcome = (*AddedMsg)(nil)
	_ dialog.Outcome = (*startedMsg)(nil)
	_ dialog.Outcome = (*tickMsg)(nil)
)

// Call returns the dialog that asked for an add of a YouTube source, a sign-in to its Google
// account or a save of its edit, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
//
//nolint:gocritic // Messages travel by value, and dialog.Claim asserts the value.
func (m AddedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a start of a Google sign-in, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m startedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a tick of the Google code's countdown, and the call's
// number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m tickMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
