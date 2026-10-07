// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Fake plays plex.tv and one Plex Media Server, serving the same address for both. Its server
// has two music libraries of generated tracks.
type Fake struct {
	// server is the HTTP server.
	server *httptest.Server
	// sections holds each music library's track count by key.
	sections map[string]int
	// accountJWT is the account token plex.tv hands out now.
	accountJWT string
	// serverToken is the token the server accepts now.
	serverToken string
	// transient is the transient token the server accepts, or "" before one is issued.
	transient string
	// pollsLeft is how many claims stay pending before approval.
	pollsLeft int
	// refreshes counts token renewals.
	refreshes int
	// storedUses counts server requests made with the stored token rather than a transient one.
	storedUses int
	// issued counts transient tokens issued.
	issued int
	// counts counts the one-track listings that read a library's total.
	counts int
	// tradeAttempts counts transient token requests.
	tradeAttempts int
	// refuseTransient makes the server answer transient token requests with 403.
	refuseTransient bool
	// mu guards every field but server.
	mu sync.Mutex
}

// fakeTrack is one generated track as the server lists it.
type fakeTrack struct {
	// RatingKey identifies the track.
	RatingKey string `json:"ratingKey"`
	// Title is the track title.
	Title string `json:"title"`
	// GrandparentTitle is the artist.
	GrandparentTitle string `json:"grandparentTitle"`
	// ParentTitle is the album.
	ParentTitle string `json:"parentTitle"`
	// Media holds the track's file.
	Media []fakeMedia `json:"Media"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Index is the track number.
	Index int `json:"index"`
	// Duration is the length in milliseconds.
	Duration int `json:"duration"`
	// AddedAt is when the server added the track, in epoch seconds.
	AddedAt int `json:"addedAt"`
}

// fakeMedia is one encoding of a generated track.
type fakeMedia struct {
	// Part holds the file.
	Part []fakePart `json:"Part"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// fakePart is the file of a generated track.
type fakePart struct {
	// Key streams the file.
	Key string `json:"key"`
	// Container is the format.
	Container string `json:"container"`
	// Size is the file size.
	Size int `json:"size"`
}

// Fake identities and values.
const (
	// Machine is the server's machine identifier.
	Machine = "machine-1"
	// ServerName is the server's name.
	ServerName = "Den"
	// statusExpired is Plex's status for an expired token.
	statusExpired = 498
	// trackLength is every generated track's length in milliseconds.
	trackLength = 60000
	// trackAdded is when every generated track was added, in epoch seconds.
	trackAdded = 1700000000
	// trackSize is every generated file's size.
	trackSize = 42
)

// New starts a fake whose sign-in is approved after pending claims, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - pending: how many claims stay pending before approval.
//   - tracks: the track count of each of the two music libraries.
//
// Returns:
//   - *Fake: the fake.
func New(t *testing.T, pending int, tracks [2]int) *Fake {
	t.Helper()

	fake := &Fake{
		server: nil, sections: map[string]int{"3": tracks[0], "4": tracks[1]}, accountJWT: "account-jwt-1",
		serverToken: "server-token-1", mu: sync.Mutex{}, pollsLeft: pending, refreshes: 0,
		transient: "", storedUses: 0, issued: 0, counts: 0, tradeAttempts: 0, refuseTransient: false,
	}

	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)

	return fake
}

// Counts returns how many one-track listings read a library's total.
//
// Returns:
//   - int: the count.
func (f *Fake) Counts() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.counts
}

// Expire makes the server and plex.tv refuse the current tokens, as after seven days.
func (f *Fake) Expire() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.accountJWT += "-old"
	f.serverToken += "-old"
}

// Refreshes returns how many times the tokens were renewed.
//
// Returns:
//   - int: the count.
func (f *Fake) Refreshes() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.refreshes
}

// RefuseTransient makes the server refuse to issue transient tokens, as some servers do for
// device-key tokens.
func (f *Fake) RefuseTransient() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.refuseTransient = true
}

// Restart forgets the transient tokens, as a server restart does.
func (f *Fake) Restart() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.transient = ""
}

// ServerToken returns the token the server accepts now.
//
// Returns:
//   - string: the token.
func (f *Fake) ServerToken() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.serverToken
}

// StoredUses returns how many server requests used the stored token instead of a transient
// one. Each such request makes a real server ask plex.tv about the token.
//
// Returns:
//   - int: the count.
func (f *Fake) StoredUses() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.storedUses
}

// TradeAttempts returns how many transient tokens were asked for.
//
// Returns:
//   - int: the count.
func (f *Fake) TradeAttempts() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.tradeAttempts
}

// URL returns the fake's address, for plex.tv and the server alike.
//
// Returns:
//   - string: the address.
func (f *Fake) URL() string {
	return f.server.URL
}

// claim answers a PIN poll: pending until the set number of polls has passed. The caller holds
// mu.
//
// Parameters:
//   - resp: the response.
func (f *Fake) claim(resp http.ResponseWriter) {
	if f.pollsLeft > 0 {
		f.pollsLeft--

		reply(resp, `{"id":42,"authToken":null}`)

		return
	}

	reply(resp, fmt.Sprintf(`{"id":42,"authToken":%q}`, f.accountJWT))
}

// issue answers a transient token request, or refuses it when set to. The caller holds mu.
//
// Parameters:
//   - resp: the response.
func (f *Fake) issue(resp http.ResponseWriter) {
	f.tradeAttempts++

	if f.refuseTransient {
		resp.WriteHeader(http.StatusForbidden)

		return
	}

	f.issued++

	f.transient = "transient-" + strconv.Itoa(f.issued)
	reply(resp, fmt.Sprintf(`{"MediaContainer":{"token":%q}}`, f.transient))
}

// renew answers a token renewal, rotating both tokens. The caller holds mu.
//
// Parameters:
//   - resp: the response.
func (f *Fake) renew(resp http.ResponseWriter) {
	f.refreshes++

	f.accountJWT = "account-jwt-" + strconv.Itoa(f.refreshes+1)
	f.serverToken = "server-token-" + strconv.Itoa(f.refreshes+1)
	reply(resp, fmt.Sprintf(`{"auth_token":%q}`, f.accountJWT))
}

// resources answers the server list, for the current account token only. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) resources(resp http.ResponseWriter, req *http.Request) {
	if req.Header.Get("X-Plex-Token") != f.accountJWT {
		resp.WriteHeader(http.StatusUnauthorized)

		return
	}

	reply(resp, fmt.Sprintf(`[{"name":%q,"clientIdentifier":%q,"provides":"server","accessToken":%q,
		"connections":[{"uri":%q,"protocol":"http","local":true,"relay":false}]}]`,
		ServerName, Machine, f.serverToken, f.server.URL))
}

// serve answers one request.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) serve(resp http.ResponseWriter, req *http.Request) {
	if req.Header.Get("X-Plex-Client-Identifier") == "" || strings.Contains(req.URL.RawQuery, "X-Plex-Token") {
		http.Error(resp, "missing identity, or a token in the URL", http.StatusBadRequest)

		return
	}

	resp.Header().Set("Content-Type", "application/json")

	f.mu.Lock()
	defer f.mu.Unlock()

	if strings.HasPrefix(req.URL.Path, "/api/v2/") {
		f.serveTV(resp, req)

		return
	}

	token := req.Header.Get("X-Plex-Token")

	switch {
	case token != "" && token == f.transient:
		f.serveServer(resp, req)
	case token == f.serverToken:
		f.storedUses++
		f.serveServer(resp, req)
	default:
		resp.WriteHeader(statusExpired)
	}
}

// serveServer answers Plex Media Server requests. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) serveServer(resp http.ResponseWriter, req *http.Request) {
	path := req.URL.Path

	switch {
	case path == "/security/token" && req.Method == http.MethodPost:
		f.issue(resp)
	case path == "/identity":
		reply(resp, fmt.Sprintf(`{"MediaContainer":{"machineIdentifier":%q}}`, Machine))
	case path == "/library/sections/all":
		reply(resp, `{"MediaContainer":{"Directory":[
			{"key":"3","title":"Music","type":"artist","scannedAt":1700000000,"contentChangedAt":1700000500},
			{"key":"2","title":"Films","type":"movie"},
			{"key":"4","title":"More Music","type":"artist","scannedAt":1700000100}]}}`)
	case strings.HasPrefix(path, "/library/sections/") && strings.HasSuffix(path, "/all"):
		f.serveTracks(resp, req, strings.TrimSuffix(strings.TrimPrefix(path, "/library/sections/"), "/all"))
	case strings.HasPrefix(path, "/library/parts/"):
		resp.Header().Set("Content-Type", "audio/flac")
		reply(resp, "fLaC")
	default:
		http.NotFound(resp, req)
	}
}

// serveTV answers plex.tv requests. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) serveTV(resp http.ResponseWriter, req *http.Request) {
	switch req.URL.Path {
	case "/api/v2/pins":
		reply(resp, `{"id":42,"code":"abcdefgh"}`)
	case "/api/v2/pins/42":
		f.claim(resp)
	case "/api/v2/auth/nonce":
		reply(resp, `{"nonce":"nonce-1"}`)
	case "/api/v2/auth/token":
		f.renew(resp)
	case "/api/v2/resources":
		f.resources(resp, req)
	default:
		http.NotFound(resp, req)
	}
}

// serveTracks answers one page of a music library's tracks. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - key: the library's key.
func (f *Fake) serveTracks(resp http.ResponseWriter, req *http.Request, key string) {
	total, ok := f.sections[key]
	if !ok {
		http.NotFound(resp, req)

		return
	}

	start, startErr := strconv.Atoi(req.URL.Query().Get("X-Plex-Container-Start"))
	size, sizeErr := strconv.Atoi(req.URL.Query().Get("X-Plex-Container-Size"))

	// Some servers read a page of none as no limit, which is slow on a large library, so the
	// fake refuses it to keep callers from relying on it.
	if startErr != nil || sizeErr != nil || size <= 0 {
		http.Error(resp, "bad paging", http.StatusBadRequest)

		return
	}

	if size == 1 && start == 0 {
		f.counts++
	}

	tracks := make([]fakeTrack, 0, max(min(size, total-start), 0))

	for i := start; i < min(start+size, total); i++ {
		id := key + "-" + strconv.Itoa(i)
		part := fakePart{Key: "/library/parts/" + id + "/1/file.flac", Container: "flac", Size: trackSize}

		tracks = append(tracks, fakeTrack{
			RatingKey: id, Title: "Track " + id, GrandparentTitle: "Band", ParentTitle: "Album " + key,
			Media: []fakeMedia{{Part: []fakePart{part}}}, Index: i + 1, Duration: trackLength, AddedAt: trackAdded,
		})
	}

	// Tracks of strings and numbers always encode.
	raw, _ := json.Marshal(tracks)

	reply(resp, fmt.Sprintf(`{"MediaContainer":{"totalSize":%d,"Metadata":%s}}`, total, raw))
}

// reply writes a response body. A failed write means the client went away, which the client
// side of the test reports.
//
// Parameters:
//   - resp: the response.
//   - body: the body.
func reply(resp http.ResponseWriter, body string) {
	_, _ = resp.Write([]byte(body)) //nolint:errcheck // The client side of the test reports a failed write.
}
