// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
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

	auth, err := TokenAuth(subsonictest.ServerUser, secrets.New(password))
	require.NoError(t, err)

	client, err := New(server.URL+"/", auth, httpx.NewClient())
	require.NoError(t, err)

	return client
}
