// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"crypto/md5" //nolint:gosec // The Subsonic protocol signs requests with MD5.
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/build"
)

// The account of the servers [NewServer] and [NewTokenServer] start.
const (
	// ServerUser is the account the servers know.
	ServerUser = "nick"
	// ServerPassword is that account's password.
	ServerPassword = "correct horse"
	// protocolVersion is the Subsonic API version the server [NewServer] starts expects.
	protocolVersion = "1.16.1"
)

// NewServer starts a server that answers like a Subsonic server.
//
// It checks the protocol parameters and the credentials the way real servers do, in the query or in
// a POST form. That is a salted token made from [ServerPassword] for [ServerUser], or [CatalogKey].
// It hands each authenticated request to handle, and fails the test for a password sent in the
// clear.
//
// Parameters:
//   - t: the test.
//   - handle: answers authenticated requests, by method path.
//
// Returns:
//   - *[httptest.Server]: the server, closed when the test ends.
func NewServer(t *testing.T, handle func(resp http.ResponseWriter, req *http.Request)) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		if req.ParseForm() != nil {
			http.Error(resp, "malformed parameters", http.StatusBadRequest)

			return
		}

		query := req.Form

		if query.Get("v") != protocolVersion || query.Get("c") != build.Name || query.Get("f") != "json" {
			http.Error(resp, "missing protocol parameters", http.StatusBadRequest)

			return
		}

		if query.Get("p") != "" {
			t.Error("the password was sent in the clear")
		}

		if !signedIn(query, ServerUser, ServerPassword) && query.Get("apiKey") != CatalogKey {
			WriteJSON(resp, `{"subsonic-response":{"status":"failed","version":"1.16.1",
				"error":{"code":40,"message":"Wrong username or password"}}}`)

			return
		}

		handle(resp, req)
	}))

	t.Cleanup(server.Close)

	return server
}

// NewTokenServer starts a fake Navidrome that takes a salted token made from [ServerPassword] for
// [ServerUser] and answers pings. It counts its albums in the header Navidrome sends the total in,
// unless total is empty.
//
// Parameters:
//   - t: the test.
//   - total: the album count to send, or "" to send none.
//
// Returns:
//   - *[httptest.Server]: the server, closed when the test ends.
func NewTokenServer(t *testing.T, total string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		query := req.URL.Query()

		if !signedIn(query, ServerUser, ServerPassword) {
			WriteJSON(resp, `{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`)

			return
		}

		if strings.HasPrefix(req.URL.Path, "/rest/getAlbumList2") && total != "" {
			resp.Header().Set("X-Total-Count", total)
		}

		WriteJSON(resp, `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
			"serverVersion":"0.58.0","openSubsonic":true}}`)
	}))

	t.Cleanup(server.Close)

	return server
}

// WriteJSON writes a JSON body as it is.
//
// Parameters:
//   - resp: the response.
//   - body: the JSON.
func WriteJSON(resp http.ResponseWriter, body string) {
	resp.Header().Set("Content-Type", "application/json")

	_, _ = resp.Write([]byte(body)) //nolint:errcheck // A client that hung up needs no answer.
}

// signedIn reports whether a request's u, s, and t parameters sign in as a user with a password.
// The token is the hex MD5 of the password followed by the salt.
//
// Parameters:
//   - query: the request's query.
//   - user: the user that may sign in.
//   - password: that user's password.
//
// Returns:
//   - bool: whether the query signs in.
func signedIn(query url.Values, user, password string) bool {
	sum := md5.Sum([]byte(password + query.Get("s"))) //nolint:gosec // The Subsonic protocol signs requests with MD5.

	return query.Get("u") == user && query.Get("t") == hex.EncodeToString(sum[:])
}
