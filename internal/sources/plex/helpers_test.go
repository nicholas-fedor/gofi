// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"crypto/ed25519"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// Fake Plex values.
const (
	// testClient is gofi's client identifier in the tests.
	testClient = "gofi-client-1"
	// testAccountJWT is the account token plex.tv hands out.
	testAccountJWT = "account-jwt-1"
	// testRefreshedJWT is the token a refresh hands out.
	testRefreshedJWT = "account-jwt-2"
	// testServerToken is the server's access token.
	testServerToken = "server-token-1"
	// testMachine is the server's machine identifier.
	testMachine = "machine-1"
)

// fakePlex plays plex.tv and one Plex Media Server. It checks every device JWT against the key
// registered with the PIN, and the server token on every server call.
type fakePlex struct {
	// t is the test.
	t *testing.T
	// public is the device key registered with the PIN.
	public ed25519.PublicKey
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
		var body struct {
			JWK jwk `json:"jwk"`
		}

		assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(f.t, tls.Ed25519.String(), body.JWK.Crv)

		raw, err := base64.RawURLEncoding.DecodeString(body.JWK.X)
		assert.NoError(f.t, err)

		f.public = raw
		_, _ = w.Write([]byte(`{"id":42,"code":"abcdefgh"}`))
	case r.URL.Path == "/api/v2/pins/42":
		f.checkDeviceJWT(r.URL.Query().Get("deviceJWT"), "")

		if !approved {
			_, _ = w.Write([]byte(`{"id":42,"authToken":null}`))

			return
		}

		_, _ = w.Write([]byte(`{"id":42,"authToken":"` + testAccountJWT + `"}`))
	case r.URL.Path == "/api/v2/auth/nonce":
		_, _ = w.Write([]byte(`{"nonce":"nonce-1"}`))
	case r.URL.Path == "/api/v2/auth/token":
		var body map[string]string

		assert.NoError(f.t, json.NewDecoder(r.Body).Decode(&body))
		f.checkDeviceJWT(body["jwt"], "nonce-1")
		_, _ = w.Write([]byte(`{"auth_token":"` + testRefreshedJWT + `"}`))
	case r.URL.Path == "/api/v2/resources":
		token := r.Header.Get("X-Plex-Token")
		if token != testAccountJWT && token != testRefreshedJWT {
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

// checkDeviceJWT verifies a device JWT's signature and claims.
//
// Parameters:
//   - token: the JWT.
//   - nonce: the nonce it must carry, or "".
func (f *fakePlex) checkDeviceJWT(token, nonce string) {
	parts := strings.Split(token, ".")
	require.Len(f.t, parts, 3, "a JWT has three parts")

	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	require.NoError(f.t, err)
	require.NotNil(f.t, f.public, "a key was registered")
	assert.True(f.t, ed25519.Verify(f.public, []byte(parts[0]+"."+parts[1]), signature), "signed by the device key")

	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(f.t, err)

	var claims map[string]any

	require.NoError(f.t, json.Unmarshal(raw, &claims))
	assert.Equal(f.t, audience, claims["aud"])
	assert.Equal(f.t, testClient, claims["iss"])

	if nonce != "" {
		assert.Equal(f.t, nonce, claims["nonce"])
	}
}

// newTestTV returns a plex.tv client against the fake with a new key.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *TV: the client.
func newTestTV(t *testing.T, fake *fakePlex) *TV {
	t.Helper()

	key, err := NewKey()
	require.NoError(t, err)

	tv, err := NewTV(httpx.NewClient(), fake.server.URL, testClient, key)
	require.NoError(t, err)

	return tv
}
