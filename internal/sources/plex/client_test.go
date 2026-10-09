// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestGuardedRedirects covers the token staying on the server it was meant for: a redirect to
// another host is not followed, so that host never sees the token, while a redirect on the same
// host still is. The client passed in keeps following redirects anywhere.
func TestGuardedRedirects(t *testing.T) {
	t.Parallel()

	var leaked atomic.Int32

	other := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Plex-Token") != "" {
			leaked.Add(1)
		}

		resp.Header().Set("Content-Type", "application/json")
		_, _ = resp.Write([]byte(`{"MediaContainer":{"machineIdentifier":"other"}}`))
	}))
	t.Cleanup(other.Close)

	origin := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/away/identity":
			http.Redirect(resp, req, other.URL+"/identity", http.StatusFound)
		case "/moved/identity":
			http.Redirect(resp, req, "/identity", http.StatusFound)
		case "/identity":
			resp.Header().Set("Content-Type", "application/json")
			_, _ = resp.Write([]byte(`{"MediaContainer":{"machineIdentifier":"origin"}}`))
		default:
			resp.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(origin.Close)

	client := &http.Client{Transport: nil, CheckRedirect: nil, Jar: nil, Timeout: 0}

	away, err := NewServer(client, origin.URL+"/away", "client-1", secrets.New("secret-token"))
	require.NoError(t, err)

	_, _, err = away.Identity(t.Context())
	require.ErrorIs(t, err, ErrBadResponse, "the redirect to another host is not followed")
	assert.Zero(t, leaked.Load(), "the other host never sees the token")

	moved, err := NewServer(client, origin.URL+"/moved", "client-1", secrets.New("secret-token"))
	require.NoError(t, err)

	machine, _, err := moved.Identity(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "origin", machine, "a redirect on the same host is followed")

	resp, err := client.Get(origin.URL + "/away/identity") //nolint:noctx // A plain GET checks the shared client.
	require.NoError(t, err)

	_ = resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode, "the shared client still follows redirects anywhere")
}
