// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"encoding"
	"encoding/json"
	"fmt"
	"log/slog"
)

// Secret holds a credential.
//
// Every way of printing, encoding, or logging it shows [Redacted] instead of the value. A secret
// that is written to a log, an error, or a JSON payload by mistake does not show its value.
//
// The value is behind a pointer, because fmt and slog's text handler print an unexported field by
// reflection without calling its methods. A struct that keeps a Secret in an unexported field then
// shows only an address.
type Secret struct {
	// value is the credential, or nil for the zero Secret.
	value *string
}

// Redacted is what a [Secret] shows in place of its value.
const Redacted = "[redacted]"

// Every interface through which a value can be printed, encoded, or logged.
var (
	_ fmt.Stringer           = Secret{}
	_ fmt.GoStringer         = Secret{}
	_ fmt.Formatter          = Secret{}
	_ slog.LogValuer         = Secret{}
	_ json.Marshaler         = Secret{}
	_ encoding.TextMarshaler = Secret{}
)

// New wraps a credential.
//
// Parameters:
//   - value: the credential.
//
// Returns:
//   - Secret: the wrapped credential.
func New(value string) Secret {
	return Secret{value: &value}
}

// Empty reports whether the secret holds nothing.
//
// Returns:
//   - bool: whether the value is "".
func (s Secret) Empty() bool {
	return s.value == nil || *s.value == ""
}

// Format writes [Redacted] for every verb.
//
// Parameters:
//   - f: the formatter state.
//   - _: the verb, ignored.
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

// LogValue returns [Redacted] as a string, for [slog] handlers.
//
// Returns:
//   - [slog.Value]: [Redacted].
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(Redacted)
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
//   - string: the credential, or "" for the zero Secret.
func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}

	return *s.value
}

// String returns [Redacted].
//
// Returns:
//   - string: [Redacted].
func (s Secret) String() string {
	return Redacted
}
