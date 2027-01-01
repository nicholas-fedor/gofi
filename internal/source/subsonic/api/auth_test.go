// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestTokenAuth covers each login getting a fresh salt and the token never being the password, and
// the token parameters going on requests.
func TestTokenAuth(t *testing.T) {
	t.Parallel()

	first, err := TokenAuth(subsonictest.ServerUser, secrets.New(subsonictest.ServerPassword))
	require.NoError(t, err)

	second, err := TokenAuth(subsonictest.ServerUser, secrets.New(subsonictest.ServerPassword))
	require.NoError(t, err)

	assert.NotEqual(t, first.Salt.Reveal(), second.Salt.Reveal(), "each login has its own salt")
	assert.Len(t, first.Token.Reveal(), 32)
	assert.NotContains(t, first.Token.Reveal(), subsonictest.ServerPassword)

	query := url.Values{}
	require.NoError(t, first.apply(query))
	assert.Equal(t, subsonictest.ServerUser, query.Get("u"))
	assert.Equal(t, first.Token.Reveal(), query.Get("t"))
	assert.Equal(t, first.Salt.Reveal(), query.Get("s"))
	assert.Empty(t, query.Get("p"))
}

// TestAPIKeyAuth covers an API key replacing the user and token, and empty credentials being
// refused.
func TestAPIKeyAuth(t *testing.T) {
	t.Parallel()

	query := url.Values{}
	auth := APIKeyAuth(secrets.New(subsonictest.CatalogKey))
	require.NoError(t, auth.apply(query))
	assert.Equal(t, url.Values{"apiKey": {subsonictest.CatalogKey}}, query)

	empty := Auth{}
	require.ErrorIs(t, empty.apply(url.Values{}), errNoCredentials)
}

// TestFieldsRoundTrip covers token and API key credentials coming back unchanged from their
// stored fields. It also covers refusing fields without an API key that lack a salt or a user name.
func TestFieldsRoundTrip(t *testing.T) {
	t.Parallel()

	token, err := TokenAuth(subsonictest.ServerUser, secrets.New(subsonictest.ServerPassword))
	require.NoError(t, err)

	back, err := AuthFromFields(subsonictest.ServerUser, token.Fields())
	require.NoError(t, err)
	assert.Equal(t, token, back)

	key := APIKeyAuth(secrets.New(subsonictest.CatalogKey))

	back, err = AuthFromFields("", key.Fields())
	require.NoError(t, err)
	assert.Equal(t, key, back)

	_, err = AuthFromFields(subsonictest.ServerUser, map[string]secrets.Secret{fieldToken: secrets.New("t")})
	require.ErrorIs(t, err, errNoCredentials)

	_, err = AuthFromFields("", token.Fields())
	require.ErrorIs(t, err, errNoCredentials)
}

// passwordAuth returns the credentials of nick made from password.
//
// Parameters:
//   - t: the test.
//   - password: the password.
//
// Returns:
//   - Auth: the credentials.
func passwordAuth(t *testing.T, password string) Auth {
	t.Helper()

	auth, err := TokenAuth(subsonictest.ServerUser, secrets.New(password))
	require.NoError(t, err)

	return auth
}

// TestLogIn covers a login that reads the server's software and its album count, and one whose
// server counts nothing. It also covers a login that fails for a refused password or an address
// that is not http or https.
func TestLogIn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	login, err := LogIn(ctx, subsonictest.NewTokenServer(t, "2104").URL, passwordAuth(t, subsonictest.ServerPassword), httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "navidrome", login.Software.Type)
	assert.Equal(t, "0.58.0", login.Software.Version)
	assert.Equal(t, 2104, login.Albums)

	login, err = LogIn(ctx, subsonictest.NewTokenServer(t, "").URL, passwordAuth(t, subsonictest.ServerPassword), httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, catalog.TotalUnknown, login.Albums)

	_, err = LogIn(ctx, subsonictest.NewTokenServer(t, "").URL, passwordAuth(t, "wrong"), httpx.NewClient())
	require.ErrorIs(t, err, errBadCredentials)

	_, err = LogIn(ctx, "music.example", passwordAuth(t, subsonictest.ServerPassword), httpx.NewClient())
	require.ErrorIs(t, err, errBadURL)
}

// TestLogInAPIKey covers a login with an API key, which reads the user the key belongs to. The login works on
// a server that lacks the method, and the user is then not known. It fails when the server does not answer.
func TestLogInAPIKey(t *testing.T) {
	t.Parallel()

	for name, catalog := range map[string]subsonictest.Catalog{
		subsonictest.ServerUser: {Albums: 2, OpenSubsonic: true},
		"":                      {Albums: 2},
	} {
		server := subsonictest.NewServer(t, catalog.Serve)

		login, err := LogIn(t.Context(), server.URL, APIKeyAuth(secrets.New(subsonictest.CatalogKey)), httpx.NewClient())
		require.NoError(t, err)
		assert.Equal(t, name, login.KeyUser)
	}

	full := subsonictest.Catalog{Albums: 2, OpenSubsonic: true}
	down := subsonictest.NewServer(t, func(resp http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/rest/tokenInfo" {
			http.Error(resp, "down", http.StatusServiceUnavailable)

			return
		}

		full.Serve(resp, req)
	})

	_, err := LogIn(t.Context(), down.URL, APIKeyAuth(secrets.New(subsonictest.CatalogKey)), httpx.NewClient())
	require.ErrorContains(t, err, "read the user of the API key")
}
