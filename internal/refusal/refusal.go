// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package refusal

// refused is a failure that is the caller's mistake. Two refusals of the same message are the
// same error, so [errors.Is] matches a refusal against its sentinel by value.
type refused string

// New returns the refusal with message.
//
// Parameters:
//   - message: what the caller got wrong, as the caller reads it.
//
// Returns:
//   - error: the refusal.
func New(message string) error {
	return refused(message)
}

// Error returns the message.
//
// Returns:
//   - string: the message.
func (e refused) Error() string {
	return string(e)
}

// Refusal marks the failure as the caller's mistake.
func (refused) Refusal() {}
