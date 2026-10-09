// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// Fake Plex values.
const (
	// testClient is gofi's client identifier in the tests.
	testClient = "gofi-client-1"
	// testAccountToken is the account token plex.tv hands out.
	testAccountToken = "account-token-1"
	// testServerToken is the server's access token.
	testServerToken = "server-token-1"
	// testMachine is the server's machine identifier.
	testMachine = "machine-1"
)

// fakePlex plays plex.tv and one Plex Media Server. It checks the PIN code on claims, the
// account token on server lists, and the server token on every server call.
type fakePlex struct {
	// t is the test.
	t *testing.T
	// mu guards approved and serverToken.
	mu sync.Mutex
	// approved reports whether the user approved the PIN.
	approved bool
	// serverToken is the token the server accepts.
	serverToken string
	// server is the HTTP server.
	server *httptest.Server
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

	fake := &fakePlex{t: t, serverToken: testServerToken}
	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)

	return fake
}

// approve marks the PIN approved.
func (f *fakePlex) approve() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.approved = true
}

// serve answers one request.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *fakePlex) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Plex-Client-Identifier") != testClient || r.Header.Get("X-Plex-Product") != product {
		http.Error(w, "missing identity", http.StatusBadRequest)

		return
	}

	if strings.Contains(r.URL.RawQuery, "X-Plex-Token") {
		f.t.Errorf("a token was sent in the URL: %s", r.URL)
	}

	w.Header().Set("Content-Type", "application/json")

	switch {
	case strings.HasPrefix(r.URL.Path, "/api/v2/"):
		f.serveTV(w, r)
	default:
		f.serveServer(w, r)
	}
}

// serveTV answers plex.tv requests.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *fakePlex) serveTV(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	approved, serverToken := f.approved, f.serverToken
	f.mu.Unlock()

	switch {
	case r.URL.Path == "/api/v2/pins" && r.Method == http.MethodPost:
		assert.Equal(f.t, "true", r.URL.Query().Get("strong"))
		_, _ = w.Write([]byte(`{"id":42,"code":"abcdefgh"}`))
	case r.URL.Path == "/api/v2/pins/42":
		assert.Equal(f.t, "abcdefgh", r.URL.Query().Get("code"))

		if !approved {
			_, _ = w.Write([]byte(`{"id":42,"authToken":null}`))

			return
		}

		_, _ = w.Write([]byte(`{"id":42,"authToken":"` + testAccountToken + `"}`))
	case r.URL.Path == "/api/v2/resources":
		token := r.Header.Get("X-Plex-Token")
		if token != testAccountToken {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		_, _ = w.Write([]byte(`[
			{"name":"Phone","provides":"client,player","accessToken":"x","connections":[]},
			{"name":"Den","clientIdentifier":"` + testMachine + `","provides":"server","owned":1,
			 "accessToken":"` + serverToken + `","connections":[
				{"uri":"` + f.server.URL + `","protocol":"http","local":"1","relay":false}]}]`))
	default:
		http.NotFound(w, r)
	}
}

// serveServer answers Plex Media Server requests.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *fakePlex) serveServer(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	want := f.serverToken
	f.mu.Unlock()

	if r.Header.Get("X-Plex-Token") != want {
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
			{"key":"3","title":"Music","type":"artist","scannedAt":1700000000,"contentChangedAt":1700000500,
			 "refreshing":false}]}}`))
	case "/library/sections/3/all":
		f.serveTracks(w, r)
	case "/library/parts/7/1700000000/file.flac":
		w.Header().Set("Content-Type", "audio/flac")
		_, _ = w.Write([]byte("fLaC"))
	default:
		http.NotFound(w, r)
	}
}

// serveTracks answers a track listing of three tracks, paged.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *fakePlex) serveTracks(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	assert.Equal(f.t, "10", query.Get("type"))

	if query.Get("X-Plex-Container-Start") != "0" {
		_, _ = w.Write([]byte(`{"MediaContainer":{"totalSize":3,"Metadata":[
			{"ratingKey":"9","title":"Exchange","grandparentTitle":"Massive Attack","parentTitle":"Mezzanine",
			 "duration":251000,"parentYear":1998}]}}`))

		return
	}

	_, _ = w.Write([]byte(`{"MediaContainer":{"totalSize":3,"Metadata":[
		{"ratingKey":7,"title":"Angel","grandparentTitle":"Massive Attack","parentTitle":"Mezzanine",
		 "index":1,"parentIndex":1,"year":1998,"duration":379000,"addedAt":1700000000,
		 "Media":[{"Part":[{"key":"/library/parts/7/1700000000/file.flac","container":"flac","size":42}]}]},
		{"ratingKey":"8","title":"Teardrop","grandparentTitle":"Massive Attack","originalTitle":"Massive Attack feat. Elizabeth Fraser",
		 "parentTitle":"Mezzanine","duration":329000,"parentYear":1998,"Media":[]}]}}`))
}

// newFakeServer returns a server client against the shared fake, with the token its server
// accepts.
//
// Parameters:
//   - t: the test.
//   - fake: the shared fake.
//
// Returns:
//   - *Server: the client.
func newFakeServer(t *testing.T, fake *plextest.Fake) *Server {
	t.Helper()

	server, err := NewServer(httpx.NewClient(), fake.URL(), testClient, secrets.New(fake.ServerToken()))
	require.NoError(t, err)

	return server
}

// cannedServer returns a server client for a server that answers every request with one status
// and body, such as a server that ignores the paging.
//
// Parameters:
//   - t: the test.
//   - status: the status of every response.
//   - body: the body of every response.
//
// Returns:
//   - *Server: the client.
func cannedServer(t *testing.T, status int, body string) *Server {
	t.Helper()

	canned := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(canned.Close)

	server, err := NewServer(httpx.NewClient(), canned.URL, testClient, secrets.New(testServerToken))
	require.NoError(t, err)

	return server
}

// refusingServer returns a server client for a server that fails the test when it is asked
// anything, for calls that must not send a request.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Server: the client.
func refusingServer(t *testing.T) *Server {
	t.Helper()

	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request for %s", r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(refusing.Close)

	server, err := NewServer(httpx.NewClient(), refusing.URL, testClient, secrets.New(testServerToken))
	require.NoError(t, err)

	return server
}

// keysOf returns the items' rating keys, in order.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - []string: the rating keys, empty for no items.
func keysOf(items []Metadata) []string {
	keys := make([]string, 0, len(items))

	for i := range items {
		keys = append(keys, string(items[i].RatingKey))
	}

	return keys
}

// newTestTV returns a plex.tv client against the fake.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *TV: the client.
func newTestTV(t *testing.T, fake *fakePlex) *TV {
	t.Helper()

	tv, err := NewTV(httpx.NewClient(), fake.server.URL, testClient)
	require.NoError(t, err)

	return tv
}
