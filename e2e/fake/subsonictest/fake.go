// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
)

// Fake is a fake Subsonic server, such as Navidrome, that serves fixture albums. It serves their
// album lists in every order gofi requests, the artist index, search, streams, transcodes from a
// time offset, scrobbles, and one playlist of every song.
//
// It accepts token logins as [Fake.User] with [Fake.Password], and logins with [Fake.APIKey].
type Fake struct {
	// server is the HTTP server.
	server *httptest.Server
	// User is the account name the server accepts.
	User string
	// Password is the password the server accepts.
	Password string
	// APIKey is the OpenSubsonic API key the server accepts.
	APIKey string
	// albums are the server's albums, newest first.
	albums []fixture.Album
	// ranges lists the Range headers of the stream calls that asked for part of a song.
	ranges []string
	// transcodes lists the time offsets, in seconds, of the stream calls that asked for a transcode
	// from one.
	transcodes []int
	// scrobbles lists the scrobble calls, in order.
	scrobbles []Scrobble
	// calls lists the method of each API call the server answered, in order. A getAlbumList2 call
	// has its list type after a space.
	calls []string
	// mu guards the recorded ranges, transcodes, scrobbles, and calls, and whether the songs are
	// FLAC files.
	mu sync.Mutex
	// flac reports whether every song is a FLAC file without a seek table instead of a WAV file.
	flac bool
}

// subsonicAlbum is an album as the Subsonic API describes it.
type subsonicAlbum struct {
	// ID identifies the album.
	ID string `json:"id"`
	// Name is the album title.
	Name string `json:"name"`
	// Artist is the album artist.
	Artist string `json:"artist"`
	// ArtistID identifies the album artist.
	ArtistID string `json:"artistId"`
	// Year is the release year.
	Year int `json:"year"`
	// SongCount is how many songs the album holds.
	SongCount int `json:"songCount"`
	// Duration is the album's length in seconds.
	Duration int `json:"duration"`
	// PlayCount is how many times the album was played, which is left out for an album never
	// played.
	PlayCount int `json:"playCount,omitempty"`
}

// subsonicSong is a song as the Subsonic API describes it.
type subsonicSong struct {
	// ID identifies the song.
	ID string `json:"id"`
	// Title is the song title.
	Title string `json:"title"`
	// Album is the album title.
	Album string `json:"album"`
	// Artist is the song artist.
	Artist string `json:"artist"`
	// Suffix is the file extension.
	Suffix string `json:"suffix"`
	// ContentType is the file's media type.
	ContentType string `json:"contentType"`
	// Duration is the song's length in seconds.
	Duration int `json:"duration"`
	// Track is the track number.
	Track int `json:"track"`
	// Year is the release year.
	Year int `json:"year"`
	// BitRate is the file's bitrate in kilobits per second.
	BitRate int `json:"bitRate"`
}

// subsonicArtist is an artist as the Subsonic API describes it.
type subsonicArtist struct {
	// ID identifies the artist.
	ID string `json:"id"`
	// Name is the artist name.
	Name string `json:"name"`
	// AlbumCount is how many albums the artist has.
	AlbumCount int `json:"albumCount"`
}

// Subsonic protocol values.
const (
	// fakeUser is the account name of a new fake server, Subsonic or Jellyfin.
	fakeUser = "listener"
	// Password is the password of a new fake.
	Password = "e2e-password"
	// subsonicAPIKey is the API key of a new fake.
	subsonicAPIKey = "e2e-api-key"
	// codeWrongCredentials is the Subsonic error code for a refused login.
	codeWrongCredentials = 40
	// codeNotFound is the Subsonic error code for a missing item.
	codeNotFound = 70
	// codeGeneric is the Subsonic error code for any other failure, such as a list type the server
	// does not know.
	codeGeneric = 0
	// wavType is the media type of the streamed songs.
	wavType = "audio/wav"
)

// Credentials returns the credentials the fake accepts or hands out, which gofi must keep secret.
//
// Returns:
//   - []string: the credentials.
func Credentials() []string {
	return []string{Password, subsonicAPIKey}
}

// New starts a fake Subsonic server that holds albums, newest first. The caller closes it.
//
// Parameters:
//   - albums: the albums, such as [fixture.DefaultLibrary].
//
// Returns:
//   - *Fake: the running server.
func New(albums []fixture.Album) *Fake {
	fake := &Fake{
		server: nil, User: fakeUser, Password: Password, APIKey: subsonicAPIKey, albums: albums, ranges: nil,
		transcodes: nil, scrobbles: nil, calls: nil, mu: sync.Mutex{}, flac: false,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /rest/{method}", fake.serve)

	fake.server = httptest.NewServer(mux)

	return fake
}

// Calls returns the API calls the server answered, such as getScanStatus, which only a copy of the
// server's listings starts with.
//
// Returns:
//   - []string: each call's method, in order. A getAlbumList2 call names its list type after a
//     space, such as getAlbumList2 byYear.
func (s *Fake) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.calls)
}

// Close stops the server.
func (s *Fake) Close() {
	s.server.Close()
}

// Ranges returns the Range headers of the stream calls that asked for part of a song.
//
// Returns:
//   - []string: the headers, in order.
func (s *Fake) Ranges() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.ranges)
}

// URL returns the server's address.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234.
func (s *Fake) URL() string {
	return s.server.URL
}

// authorized reports whether a request has the token of the server's account, or its API key
// without a user name.
//
// Parameters:
//   - query: the request's query.
//
// Returns:
//   - bool: whether the login is accepted.
func (s *Fake) authorized(query url.Values) bool {
	if query.Has("apiKey") {
		return query.Get("apiKey") == s.APIKey && !query.Has("u")
	}

	return signedIn(query, s.User, s.Password)
}

// serve answers one API call.
//
// Parameters:
//   - resp: the response.
//   - req: the request, whose path has the method's name.
func (s *Fake) serve(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	if !s.authorized(query) {
		writeSubsonic(resp, failed(codeWrongCredentials, "Wrong username or password"))

		return
	}

	method := strings.TrimSuffix(req.PathValue("method"), ".view")

	s.mu.Lock()

	s.calls = append(s.calls, strings.TrimSpace(method+" "+query.Get("type")))
	s.mu.Unlock()

	switch method {
	case "ping":
		writeSubsonic(resp, ok(nil))
	case "getScanStatus":
		writeSubsonic(resp, ok(map[string]any{"scanStatus": map[string]any{
			"scanning": false, "count": 0, "lastScan": CatalogScanned,
		}}))
	case "getAlbumList2":
		s.albumList(resp, query)
	case "getAlbum":
		s.album(resp, query.Get("id"))
	case "getArtists":
		s.artists(resp)
	case "getArtist":
		s.artist(resp, query.Get("id"))
	case "search3":
		s.search(resp, query)
	default:
		s.servePlay(resp, req, method)
	}
}

// servePlay answers the calls about playing a song, which are its stream, the transcodes the server
// starts, and its scrobbles. It hands any other call to the playlists.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - method: the API method, such as stream.
func (s *Fake) servePlay(resp http.ResponseWriter, req *http.Request, method string) {
	query := req.URL.Query()

	switch method {
	case "stream":
		s.stream(resp, req, query.Get("id"))
	case "getOpenSubsonicExtensions":
		writeSubsonic(resp, ok(map[string]any{"openSubsonicExtensions": []map[string]any{
			{"name": "transcodeOffset", "versions": []int{1}},
		}}))
	case "scrobble":
		s.scrobble(resp, query)
	default:
		s.servePlaylists(resp, method, query)
	}
}

// failed returns the body of an error response.
//
// Parameters:
//   - code: the Subsonic error code.
//   - message: the error message.
//
// Returns:
//   - map[string]any: the response body.
func failed(code int, message string) map[string]any {
	body := ok(nil)

	body["status"] = "failed"
	body["error"] = map[string]any{"code": code, "message": message}

	return body
}

// ok returns the body of a successful response with fields.
//
// Parameters:
//   - fields: the method's result, or nil.
//
// Returns:
//   - map[string]any: the response body.
func ok(fields map[string]any) map[string]any {
	body := map[string]any{
		"status": "ok", "version": "1.16.1", "type": "e2e", "serverVersion": "1.0", "openSubsonic": true,
	}

	maps.Copy(body, fields)

	return body
}

// writeSubsonic writes a response body in the Subsonic JSON envelope.
//
// Parameters:
//   - resp: the response.
//   - body: the response body.
func writeSubsonic(resp http.ResponseWriter, body map[string]any) {
	data, err := json.Marshal(map[string]any{"subsonic-response": body})
	if err != nil {
		http.Error(resp, err.Error(), http.StatusInternalServerError)

		return
	}

	resp.Header().Set("Content-Type", "application/json")

	_, _ = resp.Write(data) //nolint:errcheck // A client that hung up needs no answer.
}

// atoi reads a number from a query value.
//
// Parameters:
//   - value: the value.
//   - fallback: the number when value is missing or not a number.
//
// Returns:
//   - int: the number.
func atoi(value string, fallback int) int {
	n, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return n
}
