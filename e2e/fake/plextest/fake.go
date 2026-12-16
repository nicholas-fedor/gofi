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
	"time"
)

// Fake plays plex.tv and one Plex Media Server, serving the same address for both. Its server
// has two music libraries, which hold generated artists, albums and tracks to browse and search.
type Fake struct {
	// server is the HTTP server.
	server *httptest.Server
	// sections maps each music library's key to its album count.
	sections map[string]int
	// library holds the artists, albums and tracks to browse and search. Only Move changes it,
	// under mu.
	library *library
	// gone holds the part keys of the files Move moved away, which answer 404.
	gone map[string]bool
	// accountToken is the token that plex.tv hands out for an account and accepts.
	accountToken string
	// serverToken is the token the server accepts now.
	serverToken string
	// transient is the transient token the server accepts, or "" before one is issued.
	transient string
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
	// changed is what each music library says of when its content last changed. The library was
	// last scanned a second later.
	changed int64
	// mu guards every field but server, and the library's changes.
	mu sync.Mutex
	// refuseTransient makes the server answer transient token requests with 403.
	refuseTransient bool
	// scanning makes each music library say the server scans it now.
	scanning bool
}

// Fake identities and values.
const (
	// Machine is the server's machine identifier.
	Machine = "machine-1"
	// ServerName is the server's name.
	ServerName = "Den"
	// LinkCode is the short code of a sign-in the user approves at plex.tv/link.
	LinkCode = "K7Q4"
	// LinkExpiresIn is how many seconds a short code is valid.
	LinkExpiresIn = 900
	// ContentChanged is what each music library says of when its content last changed, until
	// Change raises it.
	ContentChanged = 4120
	// statusExpired is Plex's status for an expired token.
	statusExpired = 498
	// trackLength is every generated track's length in milliseconds.
	trackLength = 60000
	// trackAdded is when every generated track was added, in epoch seconds.
	trackAdded = 1700000000
	// LastViewed is when the user last played each track played at least once, in epoch seconds.
	LastViewed = 1791633600
	// trackSize is every generated file's size.
	trackSize = 42
)

// AlbumAdded returns when a fake server says it added the album with a number and each of its
// tracks: a second earlier for each album after the first.
//
// Parameters:
//   - number: the album's number in its library.
//
// Returns:
//   - [time.Time]: the time.
func AlbumAdded(number int) time.Time {
	return time.Unix(int64(trackAdded-number), 0)
}

// New starts a fake whose sign-in is approved after pending claims, closed when the test ends.
//
// The server's music libraries have the keys 3 and 4, and each is given one size: how many
// albums it holds, newest first. An artist has two albums and an album has two tracks, each
// track with a file. A rating key is the library's key, then a digit for the type, then the
// item's number in its library. The digit is 1 for an artist, 2 for an album or 3 for a track.
// Album 0 of library 3 is 320, by artist 310, with tracks 330 and 331. Titles follow the same
// numbers: Artist 3-0, Album 3-0, and Track 3-0-1 and 3-0-2. A search matches titles in any
// case. It finds tracks without their files, as servers may. Callers fetch those tracks by
// rating key to get the files.
//
// Each music library lists its artists by title and its albums in any of the album sorts that
// gofi requests. It lists its tracks by artist, album and track number. A listing comes one page
// at a time with the listing's total. Each listing accepts only the sorts that gofi requests and
// refuses a page of no items. Artists and tracks list in the order they were made. That is title
// order while a library has at most ten artists, so Artist 3-10 lists after Artist 3-9. Albums
// sorted by title or artist compare the bytes of their names, so Album 3-10 lists before
// Album 3-2. An album's play count is its number modulo 3. Every album of library 3 is from 1998
// with the genre Trip Hop. Every album of library 4 is from 2004 with the genres Trip Hop and
// Downtempo. Each library keys a genre with a tag ID of its own, lists the genres and decades of
// its albums, and lists one genre's or one decade's albums in any of those sorts.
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
		transient: "", storedUses: 0, issued: 0, tradeAttempts: 0, refuseTransient: false,
		gone: map[string]bool{}, ranges: nil, changed: ContentChanged, scanning: false,
	}

	fake.server = httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(fake.server.Close)

	return fake
}

// Change makes each music library say its content changed, as a scan that found changes does.
func (f *Fake) Change() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.changed++
}

// Expire gives the server a new token for gofi, so the stored one is refused until gofi looks
// the new one up on plex.tv.
func (f *Fake) Expire() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.serverToken += "-new"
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

// Scan makes each music library say the server scans it now, or that the scan ended.
//
// Parameters:
//   - scanning: whether the server scans its music libraries.
func (f *Fake) Scan(scanning bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.scanning = scanning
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

// serveSection answers a page of a music library's artists, albums or tracks, or the choices of
// one filter of its albums. It answers 404 for a library the server does not have or another
// path. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - rest: the path after /library/sections/, such as 3/all or 3/genre.
func (f *Fake) serveSection(resp http.ResponseWriter, req *http.Request, rest string) {
	key, endpoint, _ := strings.Cut(rest, "/")

	if _, ok := f.sections[key]; !ok {
		http.NotFound(resp, req)

		return
	}

	switch endpoint {
	case "all":
		f.library.serveListing(resp, req, key)
	case genreFilter, decadeFilter:
		f.library.serveFilter(resp, req, key, endpoint)
	default:
		http.NotFound(resp, req)
	}
}

// serveSections lists the server's libraries: two of music around one of films. The caller holds
// mu.
//
// Parameters:
//   - resp: the response.
func (f *Fake) serveSections(resp http.ResponseWriter) {
	state := fmt.Sprintf(`"contentChangedAt":%d,"scannedAt":%d,"refreshing":%t`, f.changed, f.changed+1, f.scanning)

	reply(resp, `{"MediaContainer":{"Directory":[
		{"key":"3","title":"Music","type":"artist",`+state+`},
		{"key":"2","title":"Films","type":"movie","contentChangedAt":1,"scannedAt":2,"refreshing":false},
		{"key":"4","title":"More Music","type":"artist",`+state+`}]}}`)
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
		f.serveSections(resp)
	case strings.HasPrefix(path, "/library/sections/"):
		f.serveSection(resp, req, strings.TrimPrefix(path, "/library/sections/"))
	case f.gone[path]:
		http.NotFound(resp, req)
	case strings.HasPrefix(path, "/library/parts/"):
		f.servePart(resp, req)
	case strings.HasPrefix(path, streamsPath):
		f.serveStream(resp, req)
	default:
		f.serveRest(resp, req)
	}
}

// reply writes a response body. A failed write means the client closed the connection, which the
// client side of the test reports.
//
// Parameters:
//   - resp: the response.
//   - body: the body.
func reply(resp http.ResponseWriter, body string) {
	_, _ = resp.Write([]byte(body)) //nolint:errcheck // The client side of the test reports a failed write.
}
