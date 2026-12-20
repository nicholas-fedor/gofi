// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"errors"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/cause"
)

// failure is a failure of a sign-in with a message of its own, which matches the categories it
// falls in.
type failure struct {
	// text is the message.
	text string
	// categories are the errors it matches, such as [ErrRefused].
	categories []error
}

// The categories a source's sign-in failures fall in, which a frontend words in its own voice.
var (
	// ErrRefused is matched by a service refusing the credentials the user gave, such as a wrong
	// password.
	ErrRefused = cause.New("the service refused the credentials", cause.SignIn)
	// ErrCodeExpired is matched by a sign-in code that expired before the user approved it.
	ErrCodeExpired = errors.New("the sign-in code expired")
	// ErrMethodOff is matched by a server that has the sign-in method turned off, such as a
	// Jellyfin server with Quick Connect off.
	ErrMethodOff = errors.New("the server has the sign-in method turned off")
	// ErrNoUser is matched by a sign-in method that needs a user and got none, such as a password
	// with no user name.
	ErrNoUser = errors.New("the sign-in needs a user name")
	// ErrUserNotTaken is matched by a user given to a sign-in method that takes none, such as an
	// API key.
	ErrUserNotTaken = errors.New("the sign-in takes no user")
	// ErrInvalidClient is matched by a service refusing the user's own app or OAuth client, such
	// as a mistyped client ID or secret.
	ErrInvalidClient = errors.New("the service refused the app")
	// ErrDenied is matched by a sign-in the user refused on the service.
	ErrDenied = errors.New("the sign-in was refused on the service")
	// ErrCodeRefused is matched by a service that does not take the sign-in's code, such as one
	// that was already used or a redirect address the app does not have.
	ErrCodeRefused = errors.New("the service refused the sign-in's code")
	// ErrRateLimited is matched by a service limiting the app's requests for now.
	ErrRateLimited = cause.New("the service is limiting the app's requests", cause.RateLimited)
	// ErrBadRedirect is matched by a pasted address that is not the sign-in's redirect address.
	ErrBadRedirect = errors.New("the address is not the sign-in's redirect address")
	// ErrOtherSignIn is matched by a pasted address that belongs to no sign-in under way, such as
	// one whose state is another sign-in's or that has no code.
	ErrOtherSignIn = errors.New("the address is not from this sign-in")
	// ErrSeveralChoices is matched by an account that offers several choices where none was named,
	// such as a Plex account with several servers.
	ErrSeveralChoices = errors.New("the account offers several choices")
	// ErrAPIDisabled is matched by a cloud project that has the service's API turned off, such as
	// the YouTube Data API.
	ErrAPIDisabled = errors.New("the service's API is not enabled in the project")
	// ErrQuota is matched by a cloud project that used up its quota of the service's API for now.
	ErrQuota = errors.New("the project used up its quota of the service's API")
)

// Failure returns a failure with its own message that matches each of the categories, for a
// source to name its failures where it defines them while a frontend words each category.
//
// Parameters:
//   - text: the message.
//   - categories: the errors it matches, such as [ErrRefused].
//
// Returns:
//   - error: the failure.
func Failure(text string, categories ...error) error {
	return &failure{text: text, categories: categories}
}

// Error returns the message.
//
// Returns:
//   - string: the message.
func (f *failure) Error() string {
	return f.text
}

// Unwrap returns the failure's categories, which [errors.Is] and [errors.As] match it by.
//
// Returns:
//   - []error: the categories.
func (f *failure) Unwrap() []error {
	return slices.Clone(f.categories)
}
