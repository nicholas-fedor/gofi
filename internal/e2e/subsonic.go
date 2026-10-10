// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"context"
	"crypto/md5" //nolint:gosec // The Subsonic protocol signs requests with MD5.
	"encoding/hex"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Subsonic is a fake Subsonic server, such as Navidrome, that serves fixture albums: their
// album lists in every order gofi asks for, search and streams. It accepts only token logins as [Subsonic.User] with
// [Subsonic.Password].
type Subsonic struct {
	// server is the HTTP server.
	server *httptest.Server
	// User is the account name the server accepts.
	User string
	// Password is the password the server accepts.
	Password string
	// albums are the albums the server holds, newest first.
	albums []Album
	// ranges lists the Range headers of the stream calls that asked for part of a song.
	ranges []string
	// mu guards ranges.
	mu sync.Mutex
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
	// PlayCount is how many times the album was played, left out for an album never played.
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
	// subsonicPassword is the password of a new fake.
	subsonicPassword = "e2e-password"
	// codeWrongCredentials is the Subsonic error code for a refused login.
	codeWrongCredentials = 40
	// codeNotFound is the Subsonic error code for a missing item.
	codeNotFound = 70
	// codeGeneric is the Subsonic error code for any other failure, such as a list type the
	// server does not know.
	codeGeneric = 0
	// wavType is the media type of the streamed songs.
	wavType = "audio/wav"
)

// NewSubsonic starts a fake Subsonic server that holds albums, newest first. The caller closes
// it.
//
// Parameters:
//   - albums: the albums, such as [DefaultLibrary].
//
// Returns:
//   - *Subsonic: the running server.
func NewSubsonic(albums []Album) *Subsonic {
	fake := &Subsonic{
		server: nil, User: fakeUser, Password: subsonicPassword, albums: albums, ranges: nil, mu: sync.Mutex{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /rest/{method}", fake.serve)

	fake.server = httptest.NewServer(mux)

	return fake
}

// AddSubsonic adds server to the sandbox as a music server named name. It keeps credentials in
// an encrypted secrets file locked with passphrase, which it creates with gofi auth init
// when the sandbox has none, then logs in with gofi source add subsonic. Start gofi with the
// same [Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Navidrome.
//   - server: the fake server.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddSubsonic(ctx context.Context, sb *Sandbox, name string, server *Subsonic, passphrase string) error {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return err
	}

	_, err = sb.Run(ctx, passphrase+"\n"+server.Password+"\n",
		"source", "add", "subsonic", name, server.URL(), "--user", server.User)

	return err
}

// Close stops the server.
func (s *Subsonic) Close() {
	s.server.Close()
}

// Ranges returns the Range headers of the stream calls that asked for part of a song, such as a
// seek's.
//
// Returns:
//   - []string: the headers, in order.
func (s *Subsonic) Ranges() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.ranges)
}

// URL returns the server's address.
//
// Returns:
//   - string: the address, such as http://127.0.0.1:41234.
func (s *Subsonic) URL() string {
	return s.server.URL
}

// authorized reports whether a request carries the token of the server's account.
//
// Parameters:
//   - query: the request's query.
//
// Returns:
//   - bool: whether the login is accepted.
func (s *Subsonic) authorized(query map[string][]string) bool {
	get := func(key string) string {
		values := query[key]
		if len(values) == 0 {
			return ""
		}

		return values[0]
	}

	sum := md5.Sum([]byte(s.Password + get("s"))) //nolint:gosec // The Subsonic protocol signs requests with MD5.

	return get("u") == s.User && get("t") == hex.EncodeToString(sum[:])
}

// serve answers one API call.
//
// Parameters:
//   - resp: the response.
//   - req: the request, whose path names the method.
func (s *Subsonic) serve(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	if !s.authorized(query) {
		writeSubsonic(resp, failed(codeWrongCredentials, "Wrong username or password"))

		return
	}

	method := strings.TrimSuffix(req.PathValue("method"), ".view")

	switch method {
	case "ping":
		writeSubsonic(resp, ok(nil))
	case "getAlbumList2":
		s.albumList(resp, query)
	case "getAlbum":
		s.album(resp, query.Get("id"))
	case "getArtist":
		s.artist(resp, query.Get("id"))
	case "search3":
		s.search(resp, query.Get("query"))
	case "stream":
		s.stream(resp, req, query.Get("id"))
	default:
		writeSubsonic(resp, failed(codeNotFound, "Unknown method "+method))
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
	writeJSON(resp, map[string]any{"subsonic-response": body})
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
