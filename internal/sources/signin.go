// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

// signInError is a failure that signing in to a source again fixes, with a message of its own.
type signInError struct {
	// text is the message.
	text string
}

// SignInError returns a failure with its own message that matches [ErrSignIn], for a source to
// name the failures a new sign-in fixes, such as credentials the service refuses, where it
// defines them.
//
// Parameters:
//   - text: the message.
//
// Returns:
//   - error: the failure.
func SignInError(text string) error {
	return &signInError{text: text}
}

// Error returns the message.
//
// Returns:
//   - string: the message.
func (e *signInError) Error() string {
	return e.text
}

// Is reports whether the failure matches target, which only [ErrSignIn] does.
//
// Parameters:
//   - target: the error to match.
//
// Returns:
//   - bool: whether target is [ErrSignIn].
func (e *signInError) Is(target error) bool {
	return target == ErrSignIn
}
