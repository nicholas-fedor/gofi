// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Status lines the flows write in their own words.
const (
	// missingCopy starts the status line that names a field left empty.
	missingCopy = "Enter the "
	// newUserSignsInCopy is the status line of an edit that changes the user without a new
	// sign-in, which the stored token cannot follow.
	newUserSignsInCopy = "Sign in again to change the user"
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
	// signInToCopy starts the title of a dialog that signs in to a server again.
	signInToCopy = "Sign in to "
	// noCount stands for an album count the server did not give.
	noCount = -1
	// badNameCopy is the status line of a source name outside the allowed form.
	badNameCopy = "Use letters, digits, dots, dashes and underscores"
	// reservedNameCopy is the status line of a name gofi keeps for its own sources.
	reservedNameCopy = "The names local and gofi are taken"
	// keyNoUserCopy is the status line of a user name given to a Subsonic source that logs in
	// with an API key, without a password.
	keyNoUserCopy = "A source with an API key takes no username"
)

// failedStatus returns the status line of a failed call: the failures the flows name in their
// own words, or the error's text with its first letter in capitals. Errors never carry a
// password or a token, because the clients redact the addresses they report.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - form.Status: the status line.
func failedStatus(err error) form.Status {
	text := capitalized(err.Error())
	if edit, ok := editFailure(err); ok {
		return form.Status{Text: edit, Tone: form.ToneFailed}
	}

	switch {
	case errors.Is(err, subsonic.ErrBadCredentials), errors.Is(err, jellyfin.ErrBadCredentials):
		text = wrongLoginCopy
	case errors.Is(err, subsonic.ErrBadURL):
		text = badURLCopy
	case errors.Is(err, errNoSecrets), errors.Is(err, secrets.ErrUnavailable):
		text = noSecretsCopy
	case errors.Is(err, errSecretsLocked):
		text = secretsLockedCopy
	case errors.Is(err, plex.ErrLinkExpired):
		text = codeExpiredCopy
	case errors.Is(err, jellyfin.ErrQuickConnectOff):
		text = quickConnectOffCopy
	case passphraseFailure(err) != nil:
		text = capitalized(passphraseFailure(err).Error())
	default:
		// The error says what failed.
	}

	return form.Status{Text: text, Tone: form.ToneFailed}
}

// signInDialogTitle returns the title of a dialog that signs in to a server again.
//
// Parameters:
//   - name: the server's name.
//
// Returns:
//   - string: the title, such as "Sign in to Navidrome".
func signInDialogTitle(name string) string {
	return signInToCopy + name
}

// editFailure returns the status line of an edit the sources refused, in the edit dialogs' own
// words: a name another source has or that gofi keeps, a name outside the allowed form, an
// address that is not http or https, and a Subsonic user name that does not fit the source's
// credentials.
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
		return nameTakenCopy, true
	case errors.Is(err, accounts.ErrBadName):
		return badNameCopy, true
	case errors.Is(err, accounts.ErrReservedName):
		return reservedNameCopy, true
	case errors.Is(err, accounts.ErrBadURL):
		return badURLCopy, true
	case errors.Is(err, subsonic.ErrNoUser):
		return missingCopy + "username", true
	case errors.Is(err, subsonic.ErrKeyHasNoUser):
		return keyNoUserCopy, true
	default:
		return "", false
	}
}

// capitalized returns text with its first letter in capitals.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the text.
func capitalized(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return text
	}

	return string(unicode.ToUpper(first)) + text[size:]
}
