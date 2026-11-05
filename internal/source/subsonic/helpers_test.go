// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Fake server account.
const (
	// testUser is the account the fake server knows.
	testUser = "nick"
	// testPassword is that account's password.
	testPassword = "correct horse"
	// testAPIKey is an API key the fake server accepts.
	testAPIKey = "key-123"
)

// Fake getAlbumList2 bodies.
const (
	// pageOfTwo is a getAlbumList2 page of two albums, with fields gofi does not read.
	pageOfTwo = `{"subsonic-response":{"status":"ok","albumList2":{"album":[
		{"id":"al1","name":"Mezzanine","title":"Mezzanine","artist":"Massive Attack","artistId":"ar1",
		 "year":1998,"songCount":11,"duration":3800,"coverArt":"al-al1","created":"2024-05-01T10:00:00Z",
		 "genre":"Trip Hop"},
		{"id":"al2","name":"Dummy","artist":"Portishead","artistId":"ar2","year":1994,"songCount":11,
		 "duration":2940}
	]}}}`
	// pageOfOne is a getAlbumList2 page of one album.
	pageOfOne = `{"subsonic-response":{"status":"ok","albumList2":{"album":[
		{"id":"al1","name":"Mezzanine","artist":"Massive Attack","artistId":"ar1","year":1998,
		 "songCount":11,"duration":3800,"created":"2024-05-01T10:00:00Z","genre":"Trip Hop"}
	]}}}`
)

// fakeServer answers like a Subsonic server: it checks credentials the way real servers do and
// hands each authenticated request to handle.
//
// Parameters:
//   - t: the test.
//   - handle: answers authenticated requests, by method path.
//
// Returns:
//   - *httptest.Server: the server, closed when the test ends.
func fakeServer(t *testing.T, handle func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		if query.Get("v") != apiVersion || query.Get("c") != build.Name || query.Get("f") != "json" {
			http.Error(w, "missing protocol parameters", http.StatusBadRequest)

			return
		}

		if query.Get("p") != "" {
			t.Errorf("the password was sent in the clear")
		}

		sum := md5.Sum([]byte(testPassword + query.Get("s")))
		tokenOK := query.Get("u") == testUser && query.Get("t") == hex.EncodeToString(sum[:])

		if !tokenOK && query.Get("apiKey") != testAPIKey {
			writeJSON(w, `{"subsonic-response":{"status":"failed","version":"1.16.1",
				"error":{"code":40,"message":"Wrong username or password"}}}`)

			return
		}

		handle(w, r)
	}))

	t.Cleanup(server.Close)

	return server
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

// newClient returns a client for server with token auth for the test account.
//
// Parameters:
//   - t: the test.
//   - server: the fake server.
//   - password: the password to log in with.
//
// Returns:
//   - *Client: the client.
func newClient(t *testing.T, server *httptest.Server, password string) *Client {
	t.Helper()

	auth, err := TokenAuth(testUser, secrets.New(password))
	require.NoError(t, err)

	client, err := New(server.URL+"/", auth, httpx.NewClient())
	require.NoError(t, err)

	return client
}
