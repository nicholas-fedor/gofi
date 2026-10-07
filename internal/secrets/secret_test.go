// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSecretNeverShows covers every way a secret could be printed, encoded or logged showing
// the redaction marker instead of the value.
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
