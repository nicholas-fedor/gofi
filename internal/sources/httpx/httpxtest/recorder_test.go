// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpxtest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRecorder covers the recorder keeping each request's method, target, headers and body,
// and finding a secret in any of them.
func TestRecorder(t *testing.T) {
	t.Parallel()

	rec := NewRecorder(t)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, rec.URL()+"/a?q=1", strings.NewReader("body"))
	require.NoError(t, err)

	req.Header.Set("X-Token", "header-secret")

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	got := rec.Requests()
	require.Len(t, got, 1)
	assert.Equal(t, http.MethodPost, got[0].Method)
	assert.Equal(t, "/a?q=1", got[0].Target)
	assert.Equal(t, "body", got[0].Body)

	for _, secret := range []string{"q=1", "body", "header-secret"} {
		assert.True(t, rec.Carried(secret), secret)
	}

	assert.False(t, rec.Carried("absent"))
}

// TestRedirects covers both redirect servers sending a request on to the target with its path
// and query, and keeping the status they were given.
func TestRedirects(t *testing.T) {
	t.Parallel()

	for _, start := range []func(*testing.T, string, int) *httptest.Server{NewRedirect, NewTLSRedirect} {
		rec := NewRecorder(t)
		server := start(t, rec.URL()+"/", http.StatusTemporaryRedirect)

		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/rest/x?k=v", strings.NewReader("b"))
		require.NoError(t, err)

		resp, err := server.Client().Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())

		got := rec.Requests()
		require.Len(t, got, 1)
		assert.Equal(t, "/rest/x?k=v", got[0].Target)
		assert.Equal(t, "b", got[0].Body, "a 307 sends the body again")
	}
}
