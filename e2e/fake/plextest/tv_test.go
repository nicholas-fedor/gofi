// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFakeSignIn covers plex.tv's side:
//   - a PIN that is pending for the set number of polls.
//   - a poll with the wrong code.
//   - the account's server list with the server's token.
//   - a revoked account token.
func TestFakeSignIn(t *testing.T) {
	t.Parallel()

	fake := New(t, 1, [2]int{1, 0})

	status, body := send(t, fake, http.MethodPost, "/api/v2/pins?strong=true", "")
	require.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"id":42,"code":"abcdefgh"}`, body)

	status, _ = send(t, fake, http.MethodGet, "/api/v2/pins/42?code=wrong", "")
	assert.Equal(t, http.StatusBadRequest, status)

	_, body = send(t, fake, http.MethodGet, "/api/v2/pins/42?code=abcdefgh", "")
	assert.JSONEq(t, `{"id":42,"authToken":null}`, body, "pending for one poll")

	_, body = send(t, fake, http.MethodGet, "/api/v2/pins/42?code=abcdefgh", "")
	assert.JSONEq(t, `{"id":42,"authToken":"account-token-1"}`, body)

	_, body = send(t, fake, http.MethodGet, "/api/v2/resources", "account-token-1")
	assert.Contains(t, body, ServerName)
	assert.Contains(t, body, fake.ServerToken())
	assert.Contains(t, body, fake.URL())

	_, body = send(t, fake, http.MethodGet, "/api/v2/user", "account-token-1")
	assert.Contains(t, body, UserID)

	fake.Revoke()

	status, _ = send(t, fake, http.MethodGet, "/api/v2/resources", "account-token-1")
	assert.Equal(t, http.StatusUnauthorized, status)

	status, _ = send(t, fake, http.MethodGet, "/api/v2/user", "account-token-1")
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, 2, fake.Lookups())

	status, _ = send(t, fake, http.MethodGet, "/api/v2/elsewhere", "")
	assert.Equal(t, http.StatusNotFound, status)
}

// TestFakeLinkSignIn covers a sign-in with the short code the user enters at plex.tv/link. The
// code says how long it is valid and is claimed as the long one is. It is pending until the
// test approves it.
func TestFakeLinkSignIn(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{1, 0})

	_, body := send(t, fake, http.MethodPost, "/api/v2/pins?strong=false", "")
	assert.JSONEq(t, `{"id":43,"code":"K7Q4","expiresIn":900}`, body)

	fake.Hold(1)

	_, body = send(t, fake, http.MethodGet, "/api/v2/pins/43?code="+LinkCode, "")
	assert.JSONEq(t, `{"id":42,"authToken":null}`, body)

	_, body = send(t, fake, http.MethodGet, "/api/v2/pins/43?code="+LinkCode, "")
	assert.JSONEq(t, `{"id":42,"authToken":"account-token-1"}`, body)
}
