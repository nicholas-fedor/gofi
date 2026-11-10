// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRecorder covers the recording transport: every host answers /identity as the server,
// a host that is down fails to connect, and every request is recorded with its token.
func TestRecorder(t *testing.T) {
	t.Parallel()

	rec := NewRecorder("down.example:32400")

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://203.0.113.7:32400/identity", http.NoBody)
	require.NoError(t, err)

	req.Header.Set("X-Plex-Token", "token-1")

	resp, err := rec.Client().Do(req)
	require.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.JSONEq(t, `{"MediaContainer":{"machineIdentifier":"`+Machine+`"}}`, string(body))

	down, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://down.example:32400/identity", http.NoBody)
	require.NoError(t, err)

	_, err = rec.Client().Do(down) //nolint:bodyclose // A refused connection has no body.
	require.ErrorIs(t, err, errRefused)

	sent := rec.Sent()
	require.Len(t, sent, 2)
	assert.Equal(t, "203.0.113.7:32400", sent[0].URL.Host)
	assert.Equal(t, "token-1", sent[0].Token)
	assert.Empty(t, sent[1].Token)

	AssertNoPlainPublicToken(t, sent[1:])
}
