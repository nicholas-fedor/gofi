// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pms

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// Fake Plex values.
const (
	// testClient is gofi's client identifier in the tests.
	testClient = "gofi-client-1"
	// testServerToken is the server's access token.
	testServerToken = "server-token-1"
	// testMachine is the server's machine identifier.
	testMachine = "machine-1"
)

// fakePlex plays one Plex Media Server, checking the server token on every call.
type fakePlex struct {
	// t is the test.
	t *testing.T
	// server is the HTTP server.
	server *httptest.Server
	// serverToken is the token the server accepts.
	serverToken string
}

// newFakePlex starts the fake, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *fakePlex: the fake.
func newFakePlex(t *testing.T) *fakePlex {
	t.Helper()

	fake := &fakePlex{t: t, server: nil, serverToken: testServerToken}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)

	return fake
}

// serve answers one request.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *fakePlex) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Plex-Client-Identifier") != testClient || r.Header.Get("X-Plex-Product") != build.Name {
		http.Error(w, "missing identity", http.StatusBadRequest)

		return
	}

	if strings.Contains(r.URL.RawQuery, "X-Plex-Token") {
		f.t.Errorf("a token was sent in the URL: %s", r.URL)
	}

	w.Header().Set("Content-Type", "application/json")
	f.serveServer(w, r)
}

// serveServer answers Plex Media Server requests.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *fakePlex) serveServer(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Plex-Token") != f.serverToken {
		w.WriteHeader(statusTokenExpired)

		return
	}

	switch r.URL.Path {
	case "/security/token":
		_, _ = w.Write([]byte(`{"MediaContainer":{"token":"transient-1"}}`))
	case "/identity":
		_, _ = w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"` + testMachine + `","version":"1.41"}}`))
	case "/library/sections/all":
		_, _ = w.Write([]byte(`{"MediaContainer":{"Directory":[
			{"key":"1","title":"Movies","type":"movie"},
			{"key":"3","title":"Music","type":"artist"}]}}`))
	case "/library/parts/7/1700000000/file.flac":
		w.Header().Set("Content-Type", "audio/flac")
		_, _ = w.Write([]byte("fLaC"))
	default:
		http.NotFound(w, r)
	}
}

// newFakeServer returns a server client against the shared fake, with the token its server accepts.
//
// Parameters:
//   - t: the test.
//   - fake: the shared fake.
//
// Returns:
//   - *MediaServer: the client.
func newFakeServer(t *testing.T, fake *plextest.Fake) *MediaServer {
	t.Helper()

	server, err := NewMediaServer(httpx.NewClient(), fake.URL(), testClient, secrets.New(fake.ServerToken()))
	require.NoError(t, err)

	return server
}

// cannedServer returns a server client for a server that returns one status and body for every
// request, such as a server that ignores the paging.
//
// Parameters:
//   - t: the test.
//   - status: the status of every response.
//   - body: the body of every response.
//
// Returns:
//   - *MediaServer: the client.
func cannedServer(t *testing.T, status int, body string) *MediaServer {
	t.Helper()

	canned := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(canned.Close)

	server, err := NewMediaServer(httpx.NewClient(), canned.URL, testClient, secrets.New(testServerToken))
	require.NoError(t, err)

	return server
}

// recordingServer returns a server client for a server that answers one request with an empty
// listing, and the URL that request asked for.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *MediaServer: the client.
//   - <-chan url.URL: the URL of the request, once it is answered.
func recordingServer(t *testing.T) (*MediaServer, <-chan url.URL) {
	t.Helper()

	asked := make(chan url.URL, 1)

	recording := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case asked <- *r.URL:
		default:
			t.Errorf("a second request for %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"size":0,"totalSize":0}}`))
	}))
	t.Cleanup(recording.Close)

	server, err := NewMediaServer(httpx.NewClient(), recording.URL, testClient, secrets.New(testServerToken))
	require.NoError(t, err)

	return server, asked
}

// refusingServer returns a server client for a server that fails the test when it is asked
// anything, for calls that must not send a request.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *MediaServer: the client.
func refusingServer(t *testing.T) *MediaServer {
	t.Helper()

	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request for %s", r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(refusing.Close)

	server, err := NewMediaServer(httpx.NewClient(), refusing.URL, testClient, secrets.New(testServerToken))
	require.NoError(t, err)

	return server
}

// keysOf returns the items' rating keys, in order.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - []string: the rating keys, or an empty list for no items.
func keysOf(items []Metadata) []string {
	keys := make([]string, 0, len(items))

	for i := range items {
		keys = append(keys, string(items[i].RatingKey))
	}

	return keys
}
