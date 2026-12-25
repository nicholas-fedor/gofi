// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpxtest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// closeRecorder is a request body that records being closed.
type closeRecorder struct {
	io.Reader

	// closed reports whether the body was closed.
	closed bool
}

// Close records the close.
//
// Returns:
//   - error: always nil.
func (c *closeRecorder) Close() error {
	c.closed = true

	return nil
}

// TestTransport covers the handler getting a copy of the request with its method, URL, headers, and
// body, the request's body being closed, and the response having the handler's status, headers, and
// body, and the request as its Request field.
func TestTransport(t *testing.T) {
	t.Parallel()

	var got *http.Request

	client := &http.Client{Transport: Transport{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r

		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.Equal(t, "ping", string(body))

		w.Header().Set("X-Answer", "pong")
		w.WriteHeader(http.StatusTeapot)

		_, _ = io.WriteString(w, "pong")
	})}}

	sent := &closeRecorder{Reader: strings.NewReader("ping"), closed: false}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://fake.test/a?q=1", sent)
	require.NoError(t, err)

	req.Header.Set("X-Token", "token")

	resp, err := client.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	require.NotNil(t, got)
	assert.NotSame(t, req, got, "the handler gets a copy of the request")
	assert.Equal(t, http.MethodPost, got.Method)
	assert.Equal(t, "http://fake.test/a?q=1", got.URL.String())
	assert.Equal(t, "token", got.Header.Get("X-Token"))
	assert.True(t, sent.closed, "the request's body is closed")

	assert.Equal(t, http.StatusTeapot, resp.StatusCode)
	assert.Equal(t, "pong", resp.Header.Get("X-Answer"))
	assert.Same(t, req, resp.Request)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "pong", string(body))
}

// TestTransportTraces covers a client trace in a request's context. It hears that the response began, as it
// does of a response from the network. A trace without that hook is left alone.
func TestTransportTraces(t *testing.T) {
	t.Parallel()

	client := &http.Client{Transport: Transport{Handler: http.NotFoundHandler()}}
	began := 0

	for _, trace := range []*httptrace.ClientTrace{{GotFirstResponseByte: func() { began++ }}, {}} {
		ctx := httptrace.WithClientTrace(t.Context(), trace)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://fake.test/", nil)
		require.NoError(t, err)

		resp, err := client.Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	}

	assert.Equal(t, 1, began)
}

// TestTransportNoBody covers a request without a body. The handler gets it with an empty body that
// is not nil.
func TestTransportNoBody(t *testing.T) {
	t.Parallel()

	var body io.ReadCloser

	transport := Transport{Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body = r.Body
	})}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://fake.test/", nil)
	require.NoError(t, err)

	resp, err := transport.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	assert.Equal(t, http.NoBody, body)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// TestRecorder covers the recorder keeping each request's method, target, headers, and body, and
// finding a secret in any of them.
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

// TestRedirects covers both redirect servers sending a request on to the target with its path and
// query, and keeping the status they were given.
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
