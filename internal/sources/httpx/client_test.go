// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errFake stands in for a transport failure.
var errFake = errors.New("connection reset")

// TestRedact covers a URL error losing its query, fragment and user info, and other errors
// passing through unchanged.
func TestRedact(t *testing.T) {
	t.Parallel()

	err := &url.Error{Op: "Get", URL: "https://me:pw@music.example/rest/ping?u=me&t=abc&s=def#x", Err: errFake}

	redacted := Redact(err)
	assert.Equal(t, `Get "https://music.example/rest/ping": connection reset`, redacted.Error())
	require.ErrorIs(t, redacted, errFake)

	assert.Equal(t, errFake, Redact(errFake))
	require.NoError(t, Redact(nil))
	assert.Equal(t, "(url)", RedactURL("://bad"))
}

// TestNewClient covers the client reaching a server.
func TestNewClient(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	resp, err := NewClient().Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
