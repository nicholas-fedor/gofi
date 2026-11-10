// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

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

	client, err := New(server.URL+"/", jellyfintest.ServerDevice, secrets.New(token), httpx.NewClient())
	require.NoError(t, err)

	return client
}
