// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Status is what the outcome of a source's last call says about it.
type Status int

// The statuses of a source.
const (
	// StatusConnected means the source answered its last call, or holds the local files.
	StatusConnected Status = iota + 1
	// StatusUnchecked means nothing has been asked of the server yet. Every server starts with
	// it, because gofi contacts none at startup.
	StatusUnchecked
	// StatusSignIn means the server refused its credentials, or they are missing.
	StatusSignIn
	// StatusOffline means the server could not be reached, or failed in some other way.
	StatusOffline
)

// StatusOf returns the status the outcome of a call gives a source.
//
// Parameters:
//   - err: the call's error, or nil.
//
// Returns:
//   - Status: [StatusConnected] for nil or a listing the source lacks ([errors.ErrUnsupported]),
//     [StatusSignIn] for an error that signing in again fixes ([sources.ErrSignIn], or a keyring
//     that cannot be reached, [secrets.ErrUnavailable]), and [StatusOffline] for any other
//     error.
func StatusOf(err error) Status {
	switch {
	case err == nil:
		return StatusConnected
	case errors.Is(err, sources.ErrSignIn), errors.Is(err, secrets.ErrUnavailable):
		// A keyring that cannot be reached holds the credentials, so signing in again keeps new
		// ones where they can be reached.
		return StatusSignIn
	case errors.Is(err, errors.ErrUnsupported):
		// The server answered and only lacks the listing, such as tracks on a plain Subsonic
		// server, so it stays connected.
		return StatusConnected
	default:
		return StatusOffline
	}
}
