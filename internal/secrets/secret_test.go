// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSecretNeverShows covers the ways a secret could be printed, encoded, or logged, each of which
// shows the redaction marker instead of the value.
func TestSecretNeverShows(t *testing.T) {
	t.Parallel()

	const value = "hunter2-token"

	secret := New(value)

	shown := make([]string, 0, 8)
	shown = append(shown,
		secret.String(), secret.GoString(),
		fmt.Sprint(secret), fmt.Sprintf("%v %+v %#v %s %q %x", secret, secret, secret, secret, secret, secret),
		fmt.Errorf("login: %v", secret).Error(),
	)

	raw, err := json.Marshal(struct {
		Token Secret `json:"token"`
	}{Token: secret})
	require.NoError(t, err)

	shown = append(shown, string(raw))

	text, err := secret.MarshalText()
	require.NoError(t, err)

	shown = append(shown, string(text))

	var logged jsonBuffer

	log := zerolog.New(&logged)
	log.Info().Interface("token", secret).Stringer("again", secret).Msg("login")

	shown = append(shown, logged.String())

	for _, out := range shown {
		assert.NotContains(t, out, value)
		assert.Contains(t, out, Redacted)
	}

	assert.Equal(t, value, secret.Reveal())
	assert.False(t, secret.Empty())
	assert.True(t, Secret{}.Empty())
	assert.True(t, New("").Empty())
	assert.Empty(t, Secret{}.Reveal())
}

// TestSecretLogValue covers slog's JSON and text handlers showing the redaction marker for a secret
// given as an attribute, inside a group, and inside a struct. It also covers LogValue itself
// resolving to the marker.
func TestSecretLogValue(t *testing.T) {
	t.Parallel()

	const (
		// value is the credential.
		value = "hunter2-token"
		// keyToken names a secret in the log.
		keyToken = "token"
		// keyAccount names a group in the log.
		keyAccount = "account"
		// keyHolder names a struct with a secret in a field.
		keyHolder = "holder"
	)

	secret := New(value)

	assert.Equal(t, slog.KindString, secret.LogValue().Kind())
	assert.Equal(t, Redacted, secret.LogValue().String())

	for name, newHandler := range map[string]func(w io.Writer) slog.Handler{
		"json": func(w io.Writer) slog.Handler { return slog.NewJSONHandler(w, nil) },
		"text": func(w io.Writer) slog.Handler { return slog.NewTextHandler(w, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			log := slog.New(newHandler(&out))
			log.InfoContext(t.Context(), "Login", slog.Any(keyToken, secret),
				slog.Group(keyAccount, slog.Any(keyToken, secret)),
				slog.Any(keyHolder, struct {
					Token Secret `json:"token"`
				}{Token: secret}))

			assert.NotContains(t, out.String(), value)
			assert.Contains(t, out.String(), Redacted)
		})
	}
}

// TestSecretZerolog covers zerolog's Interface, Any, and Fields encoding a secret through its
// MarshalJSON. They encode it as the JSON string of the redaction marker, where a plain struct
// would encode as {}. Stringer and a formatted message show the marker too.
func TestSecretZerolog(t *testing.T) {
	t.Parallel()

	const value = "hunter2-token"

	secret := New(value)

	var out bytes.Buffer

	log := zerolog.New(&out)
	log.Info().Interface("token", secret).Msg("interface")
	log.Info().Any("token", secret).Msg("any")
	log.Info().Fields(map[string]any{"token": secret}).Msg("fields")
	log.Info().Interface("holder", struct {
		Token Secret `json:"token"`
	}{Token: secret}).Msg("holder")
	log.Info().Stringer("token", secret).Msgf("format %v %+v %#v", secret, secret, secret)

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Len(t, lines, 5)

	for _, line := range lines[:3] {
		assert.Contains(t, line, `"token":"`+Redacted+`"`, "MarshalJSON encodes the secret")
	}

	assert.Contains(t, lines[3], `"holder":{"token":"`+Redacted+`"}`)
	assert.Contains(t, lines[4], `"message":"format `+Redacted+" "+Redacted+" "+Redacted+`"`)
	assert.NotContains(t, out.String(), value)
}

// TestSecretInUnexportedField covers a struct that keeps a secret in an unexported field. fmt and
// slog's text handler print such a field by reflection without calling the secret's methods,
// showing an address, never the value.
func TestSecretInUnexportedField(t *testing.T) {
	t.Parallel()

	const (
		// value is the credential.
		value = "hunter2-token"
		// keyHolder names the struct in the log.
		keyHolder = "holder"
	)

	holder := struct {
		name  string
		token Secret
	}{name: "den", token: New(value)}

	var out bytes.Buffer

	slog.New(slog.NewTextHandler(&out, nil)).InfoContext(t.Context(), "Login", slog.Any(keyHolder, holder))

	log := zerolog.New(&out)
	log.Info().Interface(keyHolder, holder).Msgf("%v %+v %#v", holder, holder, holder)

	shown := out.String() + fmt.Sprintf("%v %+v %#v", holder, holder, holder)

	assert.NotContains(t, shown, value)
	assert.Contains(t, shown, "den", "the rest of the struct still shows")
}

// jsonBuffer collects log output.
type jsonBuffer struct {
	// data holds what was written.
	data []byte
}

// Write appends p.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: len(p).
//   - error: always nil.
func (b *jsonBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)

	return len(p), nil
}

// String returns what was written.
//
// Returns:
//   - string: the log output.
func (b *jsonBuffer) String() string {
	return string(b.data)
}

// errFake is returned by fake keyrings.
var errFake = errors.New("fake failure")
