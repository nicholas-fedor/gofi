// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package status

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Status lines the dialogs share.
const (
	// MissingCopy starts the status line that names a field left empty.
	MissingCopy = "Enter the "
	// NameWhatCopy names a Name field in the status line of a field left empty.
	NameWhatCopy = "name"
	// ConnectingCopy is the status line while a login is in flight.
	ConnectingCopy = "Connecting…"
	// AddingCopy is the status line while an add is in flight.
	AddingCopy = "Adding…"
	// SavingCopy is the status line while a save is in flight.
	SavingCopy = "Saving…"
	// NewUserSignsInCopy is the status line of an edit that changes the user without a new
	// sign-in, which the stored token cannot follow.
	NewUserSignsInCopy = "Sign in again to change the user"
	// CodeExpiredCopy is the status line of a sign-in code that expired before its approval.
	CodeExpiredCopy = "The code expired"
	// NameTakenCopy is the status line of a name another source, playlist or theme has.
	NameTakenCopy = "That name is taken"
	// FolderMissingCopy is the status line of a path that names no folder that is there.
	FolderMissingCopy = "Folder not found"
)

// Status lines of the failures gofi names in its own words.
const (
	// wrongLoginCopy is the status line of a refused login.
	wrongLoginCopy = "Wrong username or password"
	// badURLCopy is the status line of an address that is not http or https.
	badURLCopy = "The server URL starts with http:// or https://"
	// noSecretsCopy is the status line when no secrets store can keep the credentials.
	noSecretsCopy = "No secrets store to keep the credentials in"
	// secretsLockedCopy is the status line when the secrets file needs its passphrase.
	secretsLockedCopy = "The secrets file is locked"
	// quickConnectOffCopy is the status line of a Jellyfin server with Quick Connect off.
	quickConnectOffCopy = "Quick Connect is off on this server"
	// badNameCopy is the status line of a source name outside the allowed form.
	badNameCopy = "Use letters, digits, dots, dashes and underscores"
	// reservedNameCopy is the status line of a name gofi keeps for its own sources.
	reservedNameCopy = "The names local and gofi are taken"
	// keyNoUserCopy is the status line of a user name given to a Subsonic source that logs in
	// with an API key, without a password.
	keyNoUserCopy = "A source with an API key takes no username"
)

// Status lines of a theme's contrast check, which the Import theme dialog and the theme editor
// share.
const (
	// ReadableCopy starts the status line of a theme that meets the contrast policy.
	ReadableCopy = "Readable"
	// hardToReadCopy starts the status line of a theme with pairs below the contrast policy.
	hardToReadCopy = "Hard to read"
	// belowPolicyCopy follows the count of the pairs below the policy.
	belowPolicyCopy = " below the contrast policy"
)

// Failed returns the status line of a failed call. The failures gofi knows show in the dialogs'
// own words. Any other shows the error's text with its first letter in capitals. Errors never
// carry a password or a token, because the clients redact the addresses they report.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func Failed(err error) form.Status {
	text := format.Capitalized(err.Error())
	if edit, ok := editFailure(err); ok {
		return form.Status{Text: edit, Tone: form.ToneFailed}
	}

	switch {
	case errors.Is(err, signin.ErrRefused):
		text = wrongLoginCopy
	case errors.Is(err, secrets.ErrNotOpen), errors.Is(err, secrets.ErrUnavailable):
		text = noSecretsCopy
	case errors.Is(err, secrets.ErrLocked):
		text = secretsLockedCopy
	case errors.Is(err, signin.ErrCodeExpired):
		text = CodeExpiredCopy
	case errors.Is(err, signin.ErrMethodOff):
		text = quickConnectOffCopy
	case secrets.PassphraseFailure(err) != nil:
		text = format.Capitalized(secrets.PassphraseFailure(err).Error())
	default:
		// The error says what failed.
	}

	return form.Status{Text: text, Tone: form.ToneFailed}
}

// editFailure returns the status line of an edit the sources refused, in the edit dialogs' own
// words. It names these refusals:
//   - a name another source has or that gofi keeps.
//   - a name outside the allowed form.
//   - an address that is not http or https.
//   - a Subsonic user name that does not fit the source's credentials.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - string: the status line.
//   - bool: whether the failure is an edit's.
func editFailure(err error) (string, bool) {
	switch {
	case errors.Is(err, accounts.ErrExists):
		return NameTakenCopy, true
	case errors.Is(err, accounts.ErrBadName):
		return badNameCopy, true
	case errors.Is(err, accounts.ErrReservedName):
		return reservedNameCopy, true
	case errors.Is(err, accounts.ErrBadURL):
		return badURLCopy, true
	case errors.Is(err, signin.ErrNoUser):
		return MissingCopy + "username", true
	case errors.Is(err, signin.ErrUserNotTaken):
		return keyNoUserCopy, true
	default:
		return "", false
	}
}

// HardToRead returns the status line of a theme with pairs below the contrast policy, such as
// "Hard to read · 2 pairs below the contrast policy".
//
// Parameters:
//   - pairs: how many pairs fall short of the policy.
//
// Returns:
//   - form.Status: the status line.
func HardToRead(pairs int) form.Status {
	text := hardToReadCopy + style.Separator + format.Count(pairs, "pair", "pairs") + belowPolicyCopy

	return form.Status{Text: text, Tone: form.ToneFailed}
}
