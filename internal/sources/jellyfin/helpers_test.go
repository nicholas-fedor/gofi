// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// The fake server's account.
const (
	// testUser is the account the fake server knows.
	testUser = "nick"
	// testPassword is that account's password.
	testPassword = "correct horse"
	// testToken is the token a login returns.
	testToken = "tok-abc123"
	// testUserID is the account's ID.
	testUserID = "user-1"
	// testDevice is the device ID the tests use.
	testDevice = "device-1"
)

// fakeServer answers like Jellyfin: logins with the test password get the test token, and every
// other request needs the token in the Authorization header, never in the URL.
//
// Parameters:
//   - t: the test.
//   - handle: answers authenticated requests.
//
// Returns:
//   - *httptest.Server: the server, closed when the test ends.
func fakeServer(t *testing.T, handle func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")

		if strings.Contains(r.URL.String(), testToken) || strings.Contains(r.URL.String(), testPassword) {
			t.Errorf("a credential was sent in the URL: %s", r.URL)
		}

		if !strings.Contains(auth, `Client="gofi"`) || !strings.Contains(auth, `DeviceId="`+testDevice+`"`) {
			http.Error(w, "missing client", http.StatusBadRequest)

			return
		}

		if r.URL.Path == "/Users/AuthenticateByName" {
			answerLogin(w, r)

			return
		}

		if !strings.Contains(auth, `Token="`+testToken+`"`) {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		handle(w, r)
	}))

	t.Cleanup(server.Close)

	return server
}

// answerLogin answers AuthenticateByName.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func answerLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"Username"` //nolint:tagliatelle // The Jellyfin wire format.
		Pw       string `json:"Pw"`       //nolint:tagliatelle // The Jellyfin wire format.
	}

	err := decodeResponse(r.Body, "login", &body)
	if err != nil || body.Username != testUser || body.Pw != testPassword {
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	writeJSON(w, `{"User":{"Id":"`+testUserID+`","Name":"Nick"},"AccessToken":"`+testToken+`"}`)
}

// writeJSON writes a JSON body.
//
// Parameters:
//   - w: the response.
//   - body: the JSON.
func writeJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

// ids returns the IDs of items in order, as an empty slice when there are none.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - []string: the IDs.
func ids(items []Item) []string {
	out := make([]string, 0, len(items))

	for i := range items {
		out = append(out, items[i].ID)
	}

	return out
}

// newClient returns a client for server, logged in when token is not empty.
//
// Parameters:
//   - t: the test.
//   - server: the fake server.
//   - token: the access token, or "".
//
// Returns:
//   - *Client: the client.
func newClient(t *testing.T, server *httptest.Server, token string) *Client {
	t.Helper()

	client, err := New(server.URL+"/", testDevice, secrets.New(token), httpx.NewClient())
	require.NoError(t, err)

	return client
}
