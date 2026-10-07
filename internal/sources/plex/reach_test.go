// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// identityServer answers /identity as a server with machine.
//
// Parameters:
//   - t: the test.
//   - machine: the machine identifier it reports.
//
// Returns:
//   - string: the server's address.
func identityServer(t *testing.T, machine string) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"` + machine + `"}}`))
	}))
	t.Cleanup(server.Close)

	return server.URL
}

// TestReach covers the best answering connection winning over a better one that is down, a
// relay losing to anything else, an impostor being passed over, and nothing answering.
func TestReach(t *testing.T) {
	t.Parallel()

	ok := identityServer(t, testMachine)
	alsoOK := identityServer(t, testMachine)
	impostor := identityServer(t, "someone-else")
	ctx := t.Context()
	client := httpx.NewClient()

	server := Resource{
		Name: "Den", ClientIdentifier: testMachine, AccessToken: testServerToken,
		Connections: []Connection{
			{URI: "http://127.0.0.1:1", Protocol: "http", Local: true},
			{URI: impostor, Protocol: "https", Local: true},
			{URI: alsoOK, Protocol: "http", Relay: true},
			{URI: ok, Protocol: "https"},
		},
	}

	best, err := Reach(ctx, client, testClient, &server)
	require.NoError(t, err)
	assert.Equal(t, ok, best, "remote https beats relay, and the local ones did not answer as the server")

	server.Connections = server.Connections[:2]
	_, err = Reach(ctx, client, testClient, &server)
	require.ErrorIs(t, err, ErrUnreachable)

	server.Connections = []Connection{{URI: "ftp://den", Protocol: "ftp"}}
	_, err = Reach(ctx, client, testClient, &server)
	require.ErrorIs(t, err, ErrUnreachable)
}

// TestRankOf covers the order of connection kinds.
func TestRankOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, rankLocal, rankOf(Connection{Local: true}))
	assert.Equal(t, rankSecure, rankOf(Connection{Protocol: "https"}))
	assert.Equal(t, rankRemote, rankOf(Connection{Protocol: "http"}))
	assert.Equal(t, rankRelay, rankOf(Connection{Local: true, Relay: true}))
}
