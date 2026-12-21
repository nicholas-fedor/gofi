// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"bytes"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestLogin covers a login returning a token that later calls use. It also covers a wrong
// password and a server that answers without a token.
func TestLogin(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"ServerName":"den","Version":"10.11.0"}`)
	})
	ctx := t.Context()

	client := newClient(t, server, "")

	login, err := client.authenticate(ctx, jellyfintest.ServerUser, secrets.New(jellyfintest.ServerPassword))
	require.NoError(t, err)
	assert.Equal(t, jellyfintest.ServerToken, login.Token.Reveal())
	assert.Equal(t, jellyfintest.CatalogUserID, login.UserID)
	assert.Equal(t, "Nick", login.UserName)

	info, err := client.Info(ctx)
	require.NoError(t, err)
	assert.Equal(t, Info{Name: "den", Version: "10.11.0"}, info)

	_, err = newClient(t, server, "").authenticate(ctx, jellyfintest.ServerUser, secrets.New("wrong"))
	require.ErrorIs(t, err, errBadCredentials)
}

// TestLoginWithoutToken covers a server that accepts a login but sends no token.
func TestLoginWithoutToken(t *testing.T) {
	t.Parallel()

	server := jellyfintest.NewServer(t, nil)
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"User":{"Id":""},"AccessToken":""}`)
	})

	_, err := newClient(t, server, "").authenticate(t.Context(), jellyfintest.ServerUser, secrets.New(jellyfintest.ServerPassword))
	require.ErrorIs(t, err, errBadResponse)

	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `nope`)
	})

	_, err = newClient(t, server, "").authenticate(t.Context(), jellyfintest.ServerUser, secrets.New(jellyfintest.ServerPassword))
	require.ErrorIs(t, err, errBadResponse)
}

// TestStreamFrom covers asking again for a song's audio from a byte. It sends the universal request
// a stream opens with, with the same query. It adds a Range header for the rest of the file, and
// the server returns those bytes.
func TestStreamFrom(t *testing.T) {
	t.Parallel()

	file := []byte("0123456789")

	var (
		mu     sync.Mutex
		ranges []string
		paths  []string
	)

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ranges = append(ranges, r.Header.Get("Range"))
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()

		w.Header().Set("Content-Type", "audio/flac")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file))
	})

	client, err := New(server.URL, jellyfintest.ServerDevice, secrets.New(jellyfintest.ServerToken), httpx.NewClient())
	require.NoError(t, err)

	opened, err := client.Stream(t.Context(), jellyfintest.CatalogUserID, "s1", StreamContainers)
	require.NoError(t, err)
	require.NoError(t, opened.Body.Close())

	resp, err := client.StreamFrom(t.Context(), jellyfintest.CatalogUserID, "s1", StreamContainers, 4)
	require.NoError(t, err)

	t.Cleanup(func() { _ = resp.Body.Close() })

	_, err = httpx.Partial(resp, 4)
	require.NoError(t, err)

	rest, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "456789", string(rest))

	mu.Lock()
	defer mu.Unlock()

	assert.Equal(t, []string{"", "bytes=4-"}, ranges)
	require.Len(t, paths, 2)
	assert.Equal(t, paths[0], paths[1], "the rest is asked for with the request the stream opened with")
}
