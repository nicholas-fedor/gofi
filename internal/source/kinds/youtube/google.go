// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// DevicePage is Google's page where the user enters the code of a Google account's sign-in.
const DevicePage = "https://www.google.com/device"

// The failures of a Google account's sign-in and calls that the frontends tell apart.
var (
	// ErrInvalidClient is returned when Google does not accept the OAuth client. That is a
	// mistyped client ID or secret, or a client of another type that the device flow refuses,
	// such as Desktop app.
	ErrInvalidClient = errors.New(
		"the OAuth client was refused: check the client ID and secret, and that the client's type is " +
			"TVs and Limited Input devices",
	)
	// ErrDenied is returned when the user refused the sign-in in the Google account.
	ErrDenied = errors.New("the sign-in was refused in the Google account")
	// ErrCodeExpired is returned when the device code expired, or was used, before the user
	// approved it. It matches [signin.ErrCodeExpired].
	ErrCodeExpired = signin.Failure("the Google code expired", signin.ErrCodeExpired)
	// ErrAPIDisabled is returned when the YouTube Data API v3 is not enabled in the project of
	// the OAuth client.
	ErrAPIDisabled = errors.New("the YouTube Data API v3 is not enabled in the Google Cloud project")
	// ErrQuota is returned when the project used up its YouTube Data API quota for the day.
	ErrQuota = errors.New("the Google Cloud project used up its YouTube Data API quota for today")
)
