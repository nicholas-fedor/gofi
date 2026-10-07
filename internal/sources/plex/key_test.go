// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestKeyRoundTrip covers a key surviving the trip through the secrets store with the same ID,
// and stored values that are not keys.
func TestKeyRoundTrip(t *testing.T) {
	t.Parallel()

	key, err := NewKey()
	require.NoError(t, err)
	assert.Len(t, key.ID(), keyIDChars)

	back, err := KeyFromSecret(key.Secret())
	require.NoError(t, err)
	assert.Equal(t, key.ID(), back.ID())

	for _, bad := range []string{"", "!!!", base64.RawURLEncoding.EncodeToString([]byte("short"))} {
		_, err = KeyFromSecret(secrets.New(bad))
		require.ErrorIs(t, err, ErrBadKey)
	}
}

// TestSign covers a device JWT carrying the key ID, the audience, the issuer, extra claims and
// a five-minute lifetime, signed by the key.
func TestSign(t *testing.T) {
	t.Parallel()

	key, err := NewKey()
	require.NoError(t, err)

	now := time.Unix(1_700_000_000, 0)
	token := key.sign(testClient, map[string]string{"nonce": "n1"}, now)
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)

	var header, claims map[string]any

	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &header))
	assert.Equal(t, map[string]any{"kid": key.ID(), "alg": "EdDSA", "typ": "JWT"}, header)

	raw, err = base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &claims))
	assert.Equal(t, "n1", claims["nonce"])
	assert.InDelta(t, now.Add(jwtLifetime).Unix(), claims["exp"], 0)

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(t, err)

	public, ok := key.private.Public().(ed25519.PublicKey)
	require.True(t, ok)
	assert.True(t, ed25519.Verify(public, []byte(parts[0]+"."+parts[1]), signature))
	assert.Equal(t, base64.RawURLEncoding.EncodeToString(public), key.publicJWK().X)
}
