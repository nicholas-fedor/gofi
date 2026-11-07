// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainztest

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// call sends one request to the fake with a token, through its in-memory client or over the
// network.
//
// Parameters:
//   - t: the test.
//   - client: the client.
//   - method: the HTTP method.
//   - target: the URL.
//   - token: the token, or "" for none.
//   - body: the body, or "".
//
// Returns:
//   - int: the status.
//   - string: the body.
func call(t *testing.T, client *http.Client, method, target, token, body string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	require.NoError(t, err)

	if token != "" {
		req.Header.Set("Authorization", "Token "+token)
	}

	resp, err := client.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, string(got)
}

// TestFake covers the fake's answers, over the network and in memory alike:
//   - a token check for the right token and a wrong one.
//   - a listen recorded.
//   - a failure on demand.
//   - bad JSON.
//   - the token in a URL.
//   - a wrong token.
//   - a path it does not serve.
func TestFake(t *testing.T) {
	t.Parallel()

	fake := New(t, "secret-42", "nick")

	for _, client := range []*http.Client{http.DefaultClient, fake.Client()} {
		status, body := call(t, client, http.MethodGet, fake.URL()+"/1/validate-token", "secret-42", "")
		assert.Equal(t, http.StatusOK, status)
		assert.Contains(t, body, `"user_name":"nick"`)

		_, body = call(t, client, http.MethodGet, fake.URL()+"/1/validate-token", "wrong", "")
		assert.Contains(t, body, `"valid":false`)

		listen := `{"listen_type":"single","payload":[{"listened_at":5,"track_metadata":{"artist_name":"A",` +
			`"track_name":"T","additional_info":{"media_player":"gofi","duration_ms":1000}}}]}`
		status, _ = call(t, client, http.MethodPost, fake.URL()+"/1/submit-listens", "secret-42", listen)
		assert.Equal(t, http.StatusOK, status)

		fake.Fail(http.StatusServiceUnavailable)

		status, _ = call(t, client, http.MethodPost, fake.URL()+"/1/submit-listens", "secret-42", listen)
		assert.Equal(t, http.StatusServiceUnavailable, status)

		status, _ = call(t, client, http.MethodPost, fake.URL()+"/1/submit-listens", "secret-42", "{")
		assert.Equal(t, http.StatusBadRequest, status)

		status, _ = call(t, client, http.MethodGet, fake.URL()+"/1/validate-token?token=secret-42", "", "")
		assert.Equal(t, http.StatusBadRequest, status)

		status, _ = call(t, client, http.MethodPost, fake.URL()+"/1/submit-listens", "wrong", listen)
		assert.Equal(t, http.StatusUnauthorized, status)

		status, _ = call(t, client, http.MethodGet, fake.URL()+"/1/stats", "secret-42", "")
		assert.Equal(t, http.StatusNotFound, status)
	}

	assert.Equal(t, []Submission{
		{Type: "single", Listens: []Listen{{Artist: "A", Title: "T", Album: "", Player: "gofi", At: 5, LengthMS: 1000}}},
		{Type: "single", Listens: []Listen{{Artist: "A", Title: "T", Album: "", Player: "gofi", At: 5, LengthMS: 1000}}},
	}, fake.Submissions())
}
