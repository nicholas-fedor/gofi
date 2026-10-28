// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"errors"
	"slices"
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
	ErrRefused = errors.New("the service refused the credentials")
	// ErrCodeExpired is matched by a sign-in code that expired before the user approved it.
	ErrCodeExpired = errors.New("the sign-in code expired")
	// ErrMethodOff is matched by a server that has the sign-in method turned off, such as a
	// Jellyfin server with Quick Connect off.
	ErrMethodOff = errors.New("the server has the sign-in method turned off")
	// ErrNoUser is matched by a sign-in method that needs a user and was given none, such as a
	// password with no user name.
	ErrNoUser = errors.New("the sign-in needs a user name")
	// ErrUserNotTaken is matched by a user given to a sign-in method that takes none, such as an
	// API key.
	ErrUserNotTaken = errors.New("the sign-in takes no user")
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

// Is reports whether the failure falls in target's category.
//
// Parameters:
//   - target: the error to match.
//
// Returns:
//   - bool: whether target is one of the failure's categories.
func (f *failure) Is(target error) bool {
	return slices.Contains(f.categories, target)
}
