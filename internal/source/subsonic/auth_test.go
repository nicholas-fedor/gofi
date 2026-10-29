// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestTokenAuth covers each login getting a fresh salt and the token never being the password.
// It also covers the token parameters going on requests.
func TestTokenAuth(t *testing.T) {
	t.Parallel()

	first, err := TokenAuth(testUser, secrets.New(testPassword))
	require.NoError(t, err)

	second, err := TokenAuth(testUser, secrets.New(testPassword))
	require.NoError(t, err)

	assert.NotEqual(t, first.Salt.Reveal(), second.Salt.Reveal(), "each login has its own salt")
	assert.Len(t, first.Token.Reveal(), 32)
	assert.NotContains(t, first.Token.Reveal(), testPassword)

	query := url.Values{}
	require.NoError(t, first.apply(query))
	assert.Equal(t, testUser, query.Get("u"))
	assert.Equal(t, first.Token.Reveal(), query.Get("t"))
	assert.Equal(t, first.Salt.Reveal(), query.Get("s"))
	assert.Empty(t, query.Get("p"))
}

// TestAPIKeyAuth covers an API key replacing the user and token, and empty credentials being
// refused.
func TestAPIKeyAuth(t *testing.T) {
	t.Parallel()

	query := url.Values{}
	auth := APIKeyAuth(secrets.New(testAPIKey))
	require.NoError(t, auth.apply(query))
	assert.Equal(t, url.Values{"apiKey": {testAPIKey}}, query)

	empty := Auth{}
	require.ErrorIs(t, empty.apply(url.Values{}), ErrNoCredentials)
}

// TestFieldsRoundTrip covers token and API key credentials surviving the trip through stored
// fields, and fields that hold neither being refused.
func TestFieldsRoundTrip(t *testing.T) {
	t.Parallel()

	token, err := TokenAuth(testUser, secrets.New(testPassword))
	require.NoError(t, err)

	back, err := AuthFromFields(testUser, token.Fields())
	require.NoError(t, err)
	assert.Equal(t, token, back)

	key := APIKeyAuth(secrets.New(testAPIKey))

	back, err = AuthFromFields("", key.Fields())
	require.NoError(t, err)
	assert.Equal(t, key, back)

	_, err = AuthFromFields(testUser, map[string]secrets.Secret{fieldToken: secrets.New("t")})
	require.ErrorIs(t, err, ErrNoCredentials)

	_, err = AuthFromFields("", token.Fields())
	require.ErrorIs(t, err, ErrNoCredentials)
}
