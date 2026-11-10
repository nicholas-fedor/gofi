// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Fake plays plex.tv and one Plex Media Server, serving the same address for both. Its server
// has two music libraries, which hold generated artists, albums and tracks to browse and search.
type Fake struct {
	// server is the HTTP server.
	server *httptest.Server
	// sections holds each music library's album count by key.
	sections map[string]int
	// library holds the artists, albums and tracks to browse and search. Only Move changes it,
	// under mu.
	library *library
	// gone holds the part keys of the files Move moved away, which answer 404.
	gone map[string]bool
	// accountToken is the account token plex.tv hands out and accepts.
	accountToken string
	// serverToken is the token the server accepts now.
	serverToken string
	// transient is the transient token the server accepts, or "" before one is issued.
	transient string
	// reports holds the play reports the server received, in order.
	reports []string
	// ranges lists the Range header of each request for a part served by byte ranges.
	ranges []string
	// pollsLeft is how many claims stay pending before approval.
	pollsLeft int
	// lookups counts server lists fetched from plex.tv.
	lookups int
	// storedUses counts server requests made with the stored token rather than a transient one.
	storedUses int
	// issued counts transient tokens issued.
	issued int
	// tradeAttempts counts transient token requests.
	tradeAttempts int
	// mu guards every field but server, and the library's changes.
	mu sync.Mutex
	// refuseTransient makes the server answer transient token requests with 403.
	refuseTransient bool
}

// Fake identities and values.
const (
	// Machine is the server's machine identifier.
	Machine = "machine-1"
	// ServerName is the server's name.
	ServerName = "Den"
	// LinkCode is the short code of a sign-in the user approves at plex.tv/link.
	LinkCode = "K7Q4"
	// LinkExpiresIn is how many seconds a short code stays valid.
	LinkExpiresIn = 900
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
// The server's music libraries have the keys 3 and 4, and each is given one size: how many
// albums it holds, newest first. An artist has two albums and an album has two tracks, each
// track with a file. A rating key is the library's key, then a digit for the type, then the
// item's number in its library. The digit is 1 for an artist, 2 for an album or 3 for a track.
// So album 0 of library 3 is 320, by artist 310, with tracks 330 and 331. Titles follow the
// same numbers: Artist 3-0, Album 3-0, and Track 3-0-1 and 3-0-2. A search matches titles in
// any case and finds tracks without their files, as servers may. So callers fetch those by
// rating key.
//
// Each music library lists its artists by title and its albums in any of the album sorts gofi
// asks for. It lists its tracks by artist, album and track number. A listing comes one page at
// a time with the listing's total. Each listing accepts only the sorts gofi asks for and
// refuses a page of none. Artists and tracks list in the order they were made. That is title
// order while a library has at most ten artists, so Artist 3-10 lists after Artist 3-9. Albums
// sorted by title or artist compare the bytes of their names, so Album 3-10 lists before
// Album 3-2. Every album shares one year, and an album's play count is its number modulo 3.
// Each music library also has an audio playlist, which [Playlist] describes.
//
// Parameters:
//   - t: the test.
//   - pending: how many claims stay pending before approval.
//   - sizes: the album count of each of the two music libraries.
//
// Returns:
//   - *Fake: the fake.
func New(t *testing.T, pending int, sizes [2]int) *Fake {
	t.Helper()

	sections := map[string]int{"3": sizes[0], "4": sizes[1]}

	fake := &Fake{
		server: nil, sections: sections, library: newLibrary(sections), accountToken: "account-token-1",
		serverToken: "server-token-1", mu: sync.Mutex{}, pollsLeft: pending, lookups: 0,
		transient: "", storedUses: 0, issued: 0, tradeAttempts: 0, refuseTransient: false, reports: nil,
		gone: map[string]bool{}, ranges: nil,
	}

	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)

	return fake
}

// Expire gives the server a new token for gofi, so the stored one is refused until gofi looks
// the new one up on plex.tv.
func (f *Fake) Expire() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.serverToken += "-new"
}

// Hold keeps the next claims pending, as while the user has not approved the code yet. Holding
// none approves the next claim.
//
// Parameters:
//   - claims: how many claims stay pending.
func (f *Fake) Hold(claims int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.pollsLeft = claims
}

// Lookups returns how many times gofi fetched the account's servers from plex.tv.
//
// Returns:
//   - int: the count.
func (f *Fake) Lookups() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.lookups
}

// Move moves the file of the track with ratingKey, as a server does once the file is replaced:
// the track's part key changes, and its old part key answers 404.
//
// Parameters:
//   - ratingKey: the track's rating key, such as 330.
func (f *Fake) Move(ratingKey string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	part := &f.library.items[ratingKey].item.Media[0].Part[0]

	f.gone[part.Key] = true
	part.Key = "/library/parts/" + ratingKey + "/2/file.flac"
}

// RefuseTransient makes the server refuse to issue transient tokens, as some servers do.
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

// Revoke makes plex.tv refuse the account token, as after the user removes gofi from the
// account's authorized devices.
func (f *Fake) Revoke() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.accountToken += "-revoked"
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

	reply(resp, fmt.Sprintf(`{"id":42,"authToken":%q}`, f.accountToken))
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

// resources answers the account's devices, for the current account token only: a player, then the
// server, which the account owns. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) resources(resp http.ResponseWriter, req *http.Request) {
	f.lookups++

	if req.Header.Get("X-Plex-Token") != f.accountToken {
		resp.WriteHeader(http.StatusUnauthorized)

		return
	}

	reply(resp, fmt.Sprintf(`[{"name":"Phone","provides":"client,player","accessToken":"x","connections":[]},
		{"name":%q,"clientIdentifier":%q,"provides":"server","owned":1,"accessToken":%q,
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

// serveSection answers a page of a music library's artists, albums or tracks, or 404 for a
// library the server does not have. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - key: the library's key.
func (f *Fake) serveSection(resp http.ResponseWriter, req *http.Request, key string) {
	if _, ok := f.sections[key]; !ok {
		http.NotFound(resp, req)

		return
	}

	f.library.serveListing(resp, req, key)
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
			{"key":"3","title":"Music","type":"artist"},
			{"key":"2","title":"Films","type":"movie"},
			{"key":"4","title":"More Music","type":"artist"}]}}`)
	case strings.HasPrefix(path, "/library/sections/") && strings.HasSuffix(path, "/all"):
		f.serveSection(resp, req, strings.TrimSuffix(strings.TrimPrefix(path, "/library/sections/"), "/all"))
	case f.gone[path]:
		http.NotFound(resp, req)
	case strings.HasPrefix(path, "/library/parts/"):
		f.servePart(resp, req)
	default:
		f.serveRest(resp, req)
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
		if req.URL.Query().Get("strong") == "false" {
			reply(resp, fmt.Sprintf(`{"id":43,"code":%q,"expiresIn":%d}`, LinkCode, LinkExpiresIn))

			return
		}

		reply(resp, `{"id":42,"code":"abcdefgh"}`)
	case "/api/v2/pins/42", "/api/v2/pins/43":
		if code := req.URL.Query().Get("code"); code != "abcdefgh" && code != LinkCode {
			http.Error(resp, "wrong code", http.StatusBadRequest)

			return
		}

		f.claim(resp)
	case "/api/v2/resources":
		f.resources(resp, req)
	default:
		http.NotFound(resp, req)
	}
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
