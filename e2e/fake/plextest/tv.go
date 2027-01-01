// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"fmt"
	"net/http"
)

// Prefixes of the tokens the fake numbers.
const (
	// accountPrefix starts every account token.
	accountPrefix = "account-token-"
	// serverPrefix starts every server token.
	serverPrefix = "server-token-"
	// transientPrefix starts every transient token.
	transientPrefix = "transient-"
)

// Credentials returns the credentials the fake accepts or hands out, which gofi must keep secret. A
// token with a number is listed by its prefix.
//
// Returns:
//   - []string: the credentials.
func Credentials() []string {
	return []string{accountPrefix, serverPrefix, transientPrefix}
}

// Hold keeps the next claims pending, such as while the user has not approved the code yet, or none
// to approve the next claim.
//
// Parameters:
//   - claims: how many claims stay pending.
func (f *Fake) Hold(claims int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.pollsLeft = claims
}

// Lookups returns how many times gofi fetched the account's servers from plex.tv.
//
// Returns:
//   - int: the count.
func (f *Fake) Lookups() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.lookups
}

// Revoke makes plex.tv refuse the account token, such as after the user removes gofi from the
// account's authorized devices.
func (f *Fake) Revoke() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.accountToken += "-revoked"
}

// accepts reports whether a request has the current account token, and refuses one that has another. The caller
// holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//
// Returns:
//   - bool: whether the request may go on.
func (f *Fake) accepts(resp http.ResponseWriter, req *http.Request) bool {
	if req.Header.Get("X-Plex-Token") != f.accountToken {
		resp.WriteHeader(http.StatusUnauthorized)

		return false
	}

	return true
}

// claim answers a PIN poll, and stays pending until the set number of polls has passed. The caller
// holds mu.
//
// Parameters:
//   - resp: the response.
func (f *Fake) claim(resp http.ResponseWriter) {
	if f.pollsLeft > 0 {
		f.pollsLeft--

		reply(resp, `{"id":42,"authToken":null}`)

		return
	}

	reply(resp, fmt.Sprintf(`{"id":42,"authToken":%q}`, f.accountToken))
}

// resources answers the account's devices for the current account token only. They are a player and
// then the server, which the account owns. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) resources(resp http.ResponseWriter, req *http.Request) {
	f.lookups++

	if !f.accepts(resp, req) {
		return
	}

	reply(resp, fmt.Sprintf(`[{"name":"Phone","provides":"client,player","accessToken":"x","connections":[]},
		{"name":%q,"clientIdentifier":%q,"provides":"server","owned":1,"accessToken":%q,
		"connections":[{"uri":%q,"protocol":"http","local":true,"relay":false}]}]`,
		ServerName, Machine, f.serverToken, f.server.URL))
}

// serveTV answers plex.tv requests. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) serveTV(resp http.ResponseWriter, req *http.Request) {
	switch req.URL.Path {
	case "/api/v2/pins":
		if req.URL.Query().Get("strong") == "false" {
			reply(resp, fmt.Sprintf(`{"id":43,"code":%q,"expiresIn":%d}`, LinkCode, LinkExpiresIn))

			return
		}

		reply(resp, `{"id":42,"code":"abcdefgh"}`)
	case "/api/v2/pins/42", "/api/v2/pins/43":
		if code := req.URL.Query().Get("code"); code != "abcdefgh" && code != LinkCode {
			http.Error(resp, "wrong code", http.StatusBadRequest)

			return
		}

		f.claim(resp)
	case "/api/v2/resources":
		f.resources(resp, req)
	case "/api/v2/user":
		f.user(resp, req)
	default:
		http.NotFound(resp, req)
	}
}

// user answers who the account's user is, for the current account token only. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) user(resp http.ResponseWriter, req *http.Request) {
	if !f.accepts(resp, req) {
		return
	}

	reply(resp, fmt.Sprintf(`{"id":7,"uuid":%q,"username":"nick"}`, UserID))
}
