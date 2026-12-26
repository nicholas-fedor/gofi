// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/cause"
)

// TestResponseErrors covers the error codes of the server that gofi tells apart and a body that is not
// Subsonic JSON. It also covers a failed status without an error and an HTTP failure. A dead
// server's error leaves the credentials out.
func TestResponseErrors(t *testing.T) {
	t.Parallel()

	bodies := map[string]string{
		"/rest/ping":    `{"subsonic-response":{"status":"failed","error":{"code":41,"message":"no tokens"}}}`,
		"/rest/search3": `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"gone"}}}`,
		"/rest/getUser": `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"odd"}}}`,
		"/rest/odd":     `{"subsonic-response":{"status":"failed"}}`,
		"/rest/html":    `<html>`,
	}

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/broken" {
			http.Error(w, "boom", http.StatusInternalServerError)

			return
		}

		subsonictest.WriteJSON(w, bodies[r.URL.Path])
	})
	client := newClient(t, server, subsonictest.ServerPassword)
	ctx := t.Context()

	_, err := client.Ping(ctx)
	require.ErrorIs(t, err, errTokenUnsupported)

	_, err = client.Search(ctx, "gone", 1, 1, 1)
	require.ErrorIs(t, err, ErrNotFound)

	_, err = client.call(ctx, "getUser", nil)

	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "getUser: server error 0: odd", err.Error())
	require.NotErrorIs(t, err, ErrNotFound)

	_, err = client.call(ctx, "odd", nil)
	require.ErrorIs(t, err, errBadResponse)

	_, err = client.call(ctx, "html", nil)
	require.ErrorIs(t, err, errBadResponse)

	_, err = client.call(ctx, "broken", nil)
	require.ErrorIs(t, err, errBadResponse)

	server.Close()

	_, err = client.Ping(ctx)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), client.auth.Token.Reveal(), "the token stays out of errors")
	assert.NotContains(t, err.Error(), "t=", "the query stays out of errors")
}

// TestStatusFailure covers what a response with an error status means.
//
// The Subsonic error a server sends with it wins, so a code 40 or 41 sent with HTTP 401 keeps its
// meaning. A bare HTTP 401 and an invalid API key are refused credentials, and any other status is
// a bad response. Streams and cover art read the status the same way.
func TestStatusFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// want is the error the call matches.
		want error
		// name names the case.
		name string
		// body is the response body.
		body string
		// status is the HTTP status.
		status int
	}{
		{name: "bare 401", status: http.StatusUnauthorized, body: "", want: errBadCredentials},
		{
			name: "401 with code 40", status: http.StatusUnauthorized, want: errBadCredentials,
			body: `{"subsonic-response":{"status":"failed","error":{"code":40,"message":"wrong"}}}`,
		},
		{
			name: "401 with code 41", status: http.StatusUnauthorized, want: errTokenUnsupported,
			body: `{"subsonic-response":{"status":"failed","error":{"code":41,"message":"no tokens"}}}`,
		},
		{
			name: "invalid API key", status: http.StatusOK, want: errBadCredentials,
			body: `{"subsonic-response":{"status":"failed","error":{"code":44,"message":"bad key"}}}`,
		},
		{name: "forbidden", status: http.StatusForbidden, body: "<html>", want: errBadResponse},
		{name: "server error", status: http.StatusInternalServerError, body: "boom", want: errBadResponse},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(server.Close)

			client := newClient(t, server, subsonictest.ServerPassword)

			_, err := client.Ping(t.Context())
			require.ErrorIs(t, err, tt.want)

			_, err = client.FileRange(t.Context(), "s1", 0, -1) //nolint:bodyclose // The call fails, with no body.
			require.ErrorIs(t, err, tt.want)

			_, err = client.CoverArt(t.Context(), "al1", 0)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

// TestWrite covers a change sent in the query, as a GET, and one sent as a form in a POST body,
// whose URL has no parameter and no signature. A form the server fails is read as any failed
// response is.
func TestWrite(t *testing.T) {
	t.Parallel()

	type sent struct {
		method string
		query  url.Values
		form   url.Values
		kind   string
	}

	requests := make(chan sent, 1)

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- sent{method: r.Method, query: r.URL.Query(), form: r.PostForm, kind: r.Header.Get("Content-Type")}

		if r.Form.Get("name") == "boom" {
			http.Error(w, "boom", http.StatusInternalServerError)

			return
		}

		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok"}}`)
	})
	client := newClient(t, server, subsonictest.ServerPassword)

	_, err := client.write(t.Context(), InQuery, "updatePlaylist", url.Values{"playlistId": {"pl0"}})
	require.NoError(t, err)

	got := <-requests
	assert.Equal(t, http.MethodGet, got.method)
	assert.Equal(t, "pl0", got.query.Get("playlistId"))
	assert.NotEmpty(t, got.query.Get("t"), "the query carries the signature")

	_, err = client.write(t.Context(), InForm, "updatePlaylist", url.Values{"songIdToAdd": {"s1", "s2"}})
	require.NoError(t, err)

	got = <-requests
	assert.Equal(t, http.MethodPost, got.method)
	assert.Equal(t, "application/x-www-form-urlencoded", got.kind)
	assert.Empty(t, got.query, "the URL carries nothing")
	assert.Equal(t, []string{"s1", "s2"}, got.form["songIdToAdd"])
	assert.Equal(t, "json", got.form.Get("f"))
	assert.NotEmpty(t, got.form.Get("t"), "the form carries the signature")

	_, err = client.write(t.Context(), InForm, "createPlaylist", url.Values{"name": {"boom"}})
	require.ErrorIs(t, err, errBadResponse)

	<-requests
}

// TestLackedMethods covers a server without getScanStatus or getOpenSubsonicExtensions. Each way such servers
// answer either call gives a [cause.NotFound] failure. A server that is down, that refuses the account, or that
// refuses every call keeps the kind of its own.
func TestLackedMethods(t *testing.T) {
	t.Parallel()

	// tests lists the answers.
	tests := []struct {
		// name names the case.
		name string
		// body is the answer's body.
		body string
		// status is its HTTP status.
		status int
		// want is the kind of the failure.
		want cause.Kind
	}{
		{name: "a general error", body: failedReply(codeGeneric), status: http.StatusOK, want: cause.NotFound},
		{
			name: "a general error with HTTP 404", body: failedReply(codeGeneric), status: http.StatusNotFound,
			want: cause.NotFound,
		},
		{name: "not found", body: failedReply(codeNotFound), status: http.StatusOK, want: cause.NotFound},
		{name: "a web page", body: "<html></html>", status: http.StatusOK, want: cause.NotFound},
		{name: "half an answer", body: halfReply, status: http.StatusOK, want: cause.Unknown},
		{name: "no answer", body: "", status: http.StatusOK, want: cause.Unknown},
		{name: "HTTP 404", body: "", status: http.StatusNotFound, want: cause.NotFound},
		{name: "HTTP 410", body: "", status: http.StatusGone, want: cause.NotFound},
		{name: "HTTP 501", body: "", status: http.StatusNotImplemented, want: cause.NotFound},
		{name: "HTTP 400", body: "", status: http.StatusBadRequest, want: cause.Unknown},
		{name: "HTTP 407", body: "", status: http.StatusProxyAuthRequired, want: cause.Unknown},
		{name: "HTTP 408", body: "", status: http.StatusRequestTimeout, want: cause.Unknown},
		{name: "HTTP 503", body: "", status: http.StatusServiceUnavailable, want: cause.ServerError},
		{name: "not allowed", body: failedReply(codeNotAuthorized), status: http.StatusOK, want: cause.Forbidden},
		{name: "signed out", body: failedReply(codeWrongCredentials), status: http.StatusOK, want: cause.SignIn},
		{name: "missing parameter", body: failedReply(10), status: http.StatusOK, want: cause.Unknown},
		{name: "older client", body: failedReply(20), status: http.StatusOK, want: cause.Unknown},
		{name: "older server", body: failedReply(30), status: http.StatusOK, want: cause.Unknown},
		{name: "trial over", body: failedReply(60), status: http.StatusOK, want: cause.Unknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)

				_, err := io.WriteString(w, tt.body)
				assert.NoError(t, err)
			})

			client := newClient(t, server, subsonictest.ServerPassword)

			_, err := client.ScanStatus(t.Context())
			require.Error(t, err)
			assert.Equal(t, tt.want, cause.Of(err), "%+v", err)

			_, err = client.Extensions(t.Context())
			require.Error(t, err)
			assert.Equal(t, tt.want, cause.Of(err), "%+v", err)
		})
	}
}
