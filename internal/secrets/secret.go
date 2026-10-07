// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"fmt"
)

// Secret holds a credential. Every way of printing or encoding it shows [Redacted] instead of
// the value, so a secret that reaches a log, an error or a JSON payload by mistake stays hidden.
type Secret struct {
	// value is the credential.
	value string
}

// Redacted is what a [Secret] shows in place of its value.
const Redacted = "[redacted]"

// New wraps a credential.
//
// Parameters:
//   - value: the credential.
//
// Returns:
//   - Secret: the wrapped credential.
func New(value string) Secret {
	return Secret{value: value}
}

// Empty reports whether the secret holds nothing.
//
// Returns:
//   - bool: whether the value is "".
func (s Secret) Empty() bool {
	return s.value == ""
}

// Format writes [Redacted] for every verb.
//
// Parameters:
//   - f: the formatter state.
//   - _: the verb, which is ignored.
func (s Secret) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(Redacted)) //nolint:errcheck // Format cannot report a failed write.
}

// GoString returns [Redacted].
//
// Returns:
//   - string: [Redacted].
func (s Secret) GoString() string {
	return Redacted
}

// MarshalJSON encodes [Redacted] as a JSON string.
//
// Returns:
//   - []byte: the JSON string.
//   - error: always nil.
func (s Secret) MarshalJSON() ([]byte, error) {
	return []byte(`"` + Redacted + `"`), nil
}

// MarshalText encodes [Redacted].
//
// Returns:
//   - []byte: [Redacted].
//   - error: always nil.
func (s Secret) MarshalText() ([]byte, error) {
	return []byte(Redacted), nil
}

// Reveal returns the credential, for the one place that sends it to a server.
//
// Returns:
//   - string: the credential.
func (s Secret) Reveal() string {
	return s.value
}

// String returns [Redacted].
//
// Returns:
//   - string: [Redacted].
func (s Secret) String() string {
	return Redacted
}
