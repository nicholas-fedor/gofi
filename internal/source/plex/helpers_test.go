// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/plex/plextest"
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
	// droppingPart is the part whose connection drops a third of the way through.
	droppingPart = "/library/parts/10/1/file.flac"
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
	// ranges lists the Range header of each request for a part served by byte ranges.
	ranges []string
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
	if r.Header.Get("X-Plex-Client-Identifier") != testClient || r.Header.Get("X-Plex-Product") != build.Name {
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
	case r.URL.Path == "/api/v2/pins" && r.Method == http.MethodPost && r.URL.Query().Get("strong") == "false":
		_, _ = w.Write([]byte(`{"id":43,"code":"K7Q4","expiresIn":900}`))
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
			{"key":"3","title":"Music","type":"artist"}]}}`))
	case "/library/parts/7/1700000000/file.flac":
		w.Header().Set("Content-Type", "audio/flac")
		_, _ = w.Write([]byte("fLaC"))
	case droppingPart:
		f.serveDropping(w, r)
	case "/library/parts/8/1/file.wav", "/library/parts/9/1/file.ogg":
		f.mu.Lock()
		f.ranges = append(f.ranges, r.Header.Get("Range"))
		f.mu.Unlock()

		file := append([]byte("OggS"), make([]byte, 5000)...)
		if strings.HasSuffix(r.URL.Path, ".wav") {
			file = wav8(5000)
		}

		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file))
	default:
		http.NotFound(w, r)
	}
}

// serveDropping sends the dropping part. Asked for the whole file, it sends a third of it and
// drops the connection. A server or network that ends a long stream does the same. Asked for a
// byte range, it sends that range.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (f *fakePlex) serveDropping(w http.ResponseWriter, r *http.Request) {
	file := droppingFile()

	if r.Header.Get("Range") != "" {
		f.mu.Lock()
		f.ranges = append(f.ranges, r.Header.Get("Range"))
		f.mu.Unlock()

		w.Header().Set("Content-Type", "audio/flac")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file))

		return
	}

	w.Header().Set("Content-Type", "audio/flac")
	w.Header().Set("Content-Length", strconv.Itoa(len(file)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file[:len(file)/3])

	flusher, flushes := w.(http.Flusher)
	hijacker, hijacks := w.(http.Hijacker)

	if !assert.True(f.t, flushes && hijacks, "the test server flushes and hands over connections") {
		return
	}

	flusher.Flush()

	conn, _, err := hijacker.Hijack()
	if assert.NoError(f.t, err) {
		_ = conn.Close()
	}
}

// droppingFile returns the dropping part's file: bytes that count up, so a part out of place
// shows.
//
// Returns:
//   - []byte: the file.
func droppingFile() []byte {
	file := make([]byte, 30000)
	for i := range file {
		file[i] = byte(i % 251)
	}

	return file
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
func newFakeServer(t *testing.T, fake *plextest.Fake) *MediaServer {
	t.Helper()

	server, err := NewMediaServer(httpx.NewClient(), fake.URL(), testClient, secrets.New(fake.ServerToken()))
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
//   - *Server: the client.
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
//   - *Server: the client.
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

// identityHandler answers /identity as a server with machine.
//
// Parameters:
//   - machine: the machine identifier it reports.
//
// Returns:
//   - [http.Handler]: the handler.
func identityHandler(machine string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"` + machine + `"}}`))
	})
}

// identityServer answers /identity as a server with machine, over plain http on loopback.
//
// Parameters:
//   - t: the test.
//   - machine: the machine identifier it reports.
//
// Returns:
//   - string: the server's address.
func identityServer(t *testing.T, machine string) string {
	t.Helper()

	server := httptest.NewServer(identityHandler(machine))
	t.Cleanup(server.Close)

	return server.URL
}

// wav8 returns an 8-bit mono WAV file at 1 kHz of frames frames.
//
// Parameters:
//   - frames: how many frames.
//
// Returns:
//   - []byte: the file.
func wav8(frames int) []byte {
	var out bytes.Buffer

	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(36+frames))
	out.WriteString("WAVEfmt ")

	for _, field := range []any{uint32(16), uint16(1), uint16(1), uint32(1000), uint32(1000), uint16(1), uint16(8)} {
		_ = binary.Write(&out, binary.LittleEndian, field)
	}

	out.WriteString("data")
	_ = binary.Write(&out, binary.LittleEndian, uint32(frames))
	out.Write(make([]byte, frames))

	return out.Bytes()
}
