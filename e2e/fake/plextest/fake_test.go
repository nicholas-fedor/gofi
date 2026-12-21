// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testClient is the client identifier the tests send.
const testClient = "client-1"

// send sends a request to the fake with a client identifier and a token when given.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//   - method: the HTTP method.
//   - target: the path and query.
//   - token: the token, or "" for none.
//
// Returns:
//   - int: the response status.
//   - string: the response body.
func send(t *testing.T, fake *Fake, method, target, token string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, fake.URL()+target, http.NoBody)
	require.NoError(t, err)

	req.Header.Set("X-Plex-Client-Identifier", testClient)

	if token != "" {
		req.Header.Set("X-Plex-Token", token)
	}

	resp, err := fake.server.Client().Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, string(body)
}

// get asks the fake's server for target with the token it accepts, and requires a 200.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//   - target: the path and query.
//
// Returns:
//   - string: the response body.
func get(t *testing.T, fake *Fake, target string) string {
	t.Helper()

	status, body := send(t, fake, http.MethodGet, target, fake.ServerToken())
	require.Equal(t, http.StatusOK, status, body)

	return body
}

// decode decodes a JSON response body.
//
// Parameters:
//   - t: the test.
//   - body: the body.
//
// Returns:
//   - T: the decoded body.
func decode[T any](t *testing.T, body string) T {
	t.Helper()

	var result T

	require.NoError(t, json.Unmarshal([]byte(body), &result))

	return result
}

// TestFakeRefusesBadRequests covers the requests the fake refuses whatever they ask for. They have
// no client identifier, a token in the URL, or a token neither the server nor plex.tv issued.
func TestFakeRefusesBadRequests(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})

	anonymous, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.URL()+"/identity", http.NoBody)
	require.NoError(t, err)

	resp, err := fake.server.Client().Do(anonymous)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "no client identifier")

	status, _ := send(t, fake, http.MethodGet, "/identity?X-Plex-Token="+fake.ServerToken(), "")
	assert.Equal(t, http.StatusBadRequest, status, "a token in the URL")

	status, _ = send(t, fake, http.MethodGet, "/identity", "made-up")
	assert.Equal(t, statusExpired, status, "an unknown token")
}

// TestFakeServerToken covers the stored token working and counting as a stored use, until Expire
// gives the server a new one.
func TestFakeServerToken(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})
	stored := fake.ServerToken()

	assert.Contains(t, get(t, fake, "/identity"), Machine)
	assert.Equal(t, 1, fake.StoredUses())

	fake.Expire()

	status, _ := send(t, fake, http.MethodGet, "/identity", stored)
	assert.Equal(t, statusExpired, status)
	assert.NotEqual(t, stored, fake.ServerToken())
	assert.Contains(t, get(t, fake, "/identity"), Machine, "the new token works")
}

// TestFakeTransient covers trading the stored token for a transient one that works without
// counting as a stored use. It also covers a restart ending it and a server that refuses to
// issue one.
func TestFakeTransient(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})

	status, body := send(t, fake, http.MethodPost, "/security/token?type=delegation&scope=all", fake.ServerToken())
	require.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"MediaContainer":{"token":"transient-1"}}`, body)

	status, _ = send(t, fake, http.MethodGet, "/identity", "transient-1")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, 1, fake.StoredUses(), "only the trade used the stored token")

	fake.Restart()

	status, _ = send(t, fake, http.MethodGet, "/identity", "transient-1")
	assert.Equal(t, statusExpired, status, "a restart ends transient tokens")

	fake.RefuseTransient()

	status, _ = send(t, fake, http.MethodPost, "/security/token", fake.ServerToken())
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, 2, fake.TradeAttempts())
}

// TestFakeServerRoutes covers the server's other answers. It answers its libraries and a file. It
// refuses a library or path it does not have, and a library listing of an item type it does not
// list.
func TestFakeServerRoutes(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})

	// tests lists each path asked for and how the server answers it.
	tests := []struct {
		// name names the case.
		name string
		// target is the path and query asked for.
		target string
		// want is text the body should hold.
		want string
		// status is the HTTP status of the answer.
		status int
	}{
		{name: "libraries", target: "/library/sections/all", want: `"title":"More Music"`, status: http.StatusOK},
		{name: "file", target: "/library/parts/330/1/file.flac", want: "fLaC", status: http.StatusOK},
		{name: "unknown library", target: "/library/sections/9/all?type=9", want: "", status: http.StatusNotFound},
		{name: "unknown type", target: "/library/sections/3/all?type=1", want: "", status: http.StatusBadRequest},
		{name: "unknown path", target: "/elsewhere", want: "", status: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			status, body := send(t, fake, http.MethodGet, tt.target, fake.ServerToken())
			assert.Equal(t, tt.status, status)
			assert.Contains(t, body, tt.want)
		})
	}
}

// TestFakeMove covers moving a track's file, after which the track's own metadata lists the new
// part key, which streams, while the old one answers 404.
func TestFakeMove(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})
	fake.Move("330")

	assert.Contains(t, get(t, fake, "/library/metadata/330"), "/library/parts/330/2/file.flac")
	assert.Equal(t, "fLaC", get(t, fake, "/library/parts/330/2/file.flac"))

	status, _ := send(t, fake, http.MethodGet, "/library/parts/330/1/file.flac", fake.ServerToken())
	assert.Equal(t, http.StatusNotFound, status)
}
