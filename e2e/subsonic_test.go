// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// fakeClient returns gofi's own Subsonic client of a fake server, signed in with a token.
//
// Parameters:
//   - t: the test.
//   - server: the fake server.
//
// Returns:
//   - *subsonic.Client: the client.
func fakeClient(t *testing.T, server *Subsonic) *subsonic.Client {
	t.Helper()

	auth, err := subsonic.TokenAuth(server.User, secrets.New(server.Password))
	require.NoError(t, err)

	client, err := subsonic.New(server.URL(), auth, httpx.NewClient())
	require.NoError(t, err)

	return client
}

// TestSubsonicLogins covers the fake's logins through gofi's own Subsonic client: a token and
// the API key are accepted, and a wrong API key is refused as gofi's client reads a refusal.
func TestSubsonicLogins(t *testing.T) {
	t.Parallel()

	server := NewSubsonic(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	_, err := fakeClient(t, server).Ping(t.Context())
	require.NoError(t, err)

	keyed, err := subsonic.New(server.URL(), subsonic.APIKeyAuth(secrets.New(server.APIKey)), httpx.NewClient())
	require.NoError(t, err)

	_, err = keyed.Ping(t.Context())
	require.NoError(t, err)

	wrong, err := subsonic.New(server.URL(), subsonic.APIKeyAuth(secrets.New("not-the-key")), httpx.NewClient())
	require.NoError(t, err)

	_, err = wrong.Ping(t.Context())
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)
}
