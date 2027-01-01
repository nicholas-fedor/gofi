// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Catalog is what a fake Subsonic server holds. Its albums are numbered from 0, the newest first,
// or are the albums of a list. Each artist has two numbered albums, and each album has two songs.
type Catalog struct {
	// List, when set, holds the server's albums, the newest first, in place of numbered ones.
	// Searches and album tracks still cover the numbered albums only.
	List []Album
	// Albums is how many numbered albums the server holds.
	Albums int
	// Total makes getAlbumList2 send the x-total-count header.
	Total bool
	// OpenSubsonic makes the ping report the OpenSubsonic extensions. It also makes search3 answer
	// the query that matches everything with every song.
	OpenSubsonic bool
	// Scanning makes getScanStatus say a scan runs.
	Scanning bool
}

// The catalog's limits and credentials.
const (
	// CatalogKey is the API key the catalog's server accepts.
	CatalogKey = "key-123"
	// CatalogScanned is when the catalog says its last scan ended, in ISO 8601.
	CatalogScanned = "2026-10-09T08:00:00Z"
	// CatalogPlayed is when an OpenSubsonic catalog says the user last played each song played at
	// least once, in ISO 8601.
	CatalogPlayed = "2026-10-10T12:00:00Z"
	// catalogPage is the most albums the catalog sends in one call.
	catalogPage = 500
	// catalogArtSize is the only cover size the catalog serves, and the size gofi requests.
	catalogArtSize = 600
	// albumsPerArtist is how many numbered albums each artist has.
	albumsPerArtist = 2
	// songsPerAlbum is how many songs each numbered album has.
	songsPerAlbum = 2
	// artistsPerGroup is how many artists getArtists lists under one index group.
	artistsPerGroup = 2
	// codeBadParameter is the Subsonic error code for a missing or bad parameter.
	codeBadParameter = 10
	// replyError is the response field for a failure.
	replyError = "error"
	// fieldAlbum is the response field that holds albums.
	fieldAlbum = "album"
	// songIDPrefix marks a song's ID.
	songIDPrefix = "s"
	// albumIDPrefix marks an album's ID.
	albumIDPrefix = "al"
	// artistIDPrefix marks an artist's ID.
	artistIDPrefix = "ar"
	// allSongsQuery is the search3 query that matches everything on an OpenSubsonic server.
	allSongsQuery = `""`
)

// Serve answers one request the way a Subsonic server would.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (c Catalog) Serve(resp http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	if query.Get("apiKey") != CatalogKey {
		catalogError(resp, codeWrongCredentials, "Wrong username or password")

		return
	}

	handlers := map[string]func(http.ResponseWriter, url.Values){
		"/rest/ping":          c.ping,
		"/rest/getScanStatus": c.scanStatus,
		"/rest/getArtists":    c.artistIndex,
		"/rest/getAlbumList2": c.albumList,
		"/rest/getAlbum":      c.album,
		"/rest/getArtist":     c.artist,
		"/rest/getSong":       c.song,
		"/rest/getCoverArt":   c.coverArt,
		"/rest/search3":       c.search,
		"/rest/scrobble":      c.scrobble,
		"/rest/tokenInfo":     c.tokenInfo,

		"/rest/getOpenSubsonicExtensions": c.extensions,
		"/rest/getLyricsBySongId":         c.lyricsByID,
		"/rest/getLyrics":                 c.plainLyrics,
	}

	handler, ok := handlers[req.URL.Path]
	if !ok {
		http.NotFound(resp, req)

		return
	}

	handler(resp, query)
}

// album answers getAlbum with a numbered album and its songs, or error 70 for any other ID.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) album(resp http.ResponseWriter, query url.Values) {
	number, ok := c.number(query.Get("id"))
	if !ok {
		catalogError(resp, codeNotFound, "Album not found")

		return
	}

	album := struct {
		Album

		Song []Song `json:"song"`
	}{Album: catalogAlbum(number), Song: CatalogSongs(number)}

	WriteReply(resp, fieldAlbum, album)
}

// artistIndex answers getArtists with every artist, two to an index group.
//
// Parameters:
//   - resp: the response.
func (c Catalog) artistIndex(resp http.ResponseWriter, _ url.Values) {
	artists := (c.Albums + 1) / albumsPerArtist
	groups := make([]map[string]any, 0, (artists+1)/artistsPerGroup)

	for first := 0; first < artists; first += artistsPerGroup {
		group := make([]catalogArtist, 0, artistsPerGroup)

		for number := first; number < min(first+artistsPerGroup, artists); number++ {
			group = append(group, catalogArtist{
				ID: artistIDPrefix + strconv.Itoa(number), Name: "Artist " + strconv.Itoa(number),
				AlbumCount: min(albumsPerArtist, c.Albums-number*albumsPerArtist),
			})
		}

		groups = append(groups, map[string]any{"name": strconv.Itoa(first), "artist": group})
	}

	WriteReply(resp, "artists", map[string]any{"index": groups})
}

// coverArt answers getCoverArt with the cover of a numbered album at the size asked for. It answers
// an empty image for the album named empty, and the server's not found error for anything else.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) coverArt(resp http.ResponseWriter, query url.Values) {
	id := query.Get("id")

	if id == "empty" {
		resp.Header().Set("Content-Type", "image/png")

		return
	}

	if _, ok := c.number(id); !ok || query.Get("size") != strconv.Itoa(catalogArtSize) {
		catalogError(resp, codeNotFound, "Cover art not found")

		return
	}

	resp.Header().Set("Content-Type", "image/png")

	_, _ = resp.Write(CatalogCover(id)) //nolint:errcheck,gosec // A test server's image, for a client that may hang up.
}

// everySong answers search3 with the query that matches everything.
//
// As an OpenSubsonic server, it answers with one page of every song by songOffset and songCount, in
// album order and at most 500 at a time. As any other server, it answers with no songs. It refuses
// a call that requests artists or albums too.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) everySong(resp http.ResponseWriter, query url.Values) {
	offset, offsetErr := strconv.Atoi(query.Get("songOffset"))
	count, countErr := strconv.Atoi(query.Get("songCount"))

	badPage := offsetErr != nil || countErr != nil || offset < 0 || count < 1
	otherKinds := query.Get(countArtists) != "0" || query.Get(countAlbums) != "0"

	if badPage || otherKinds {
		catalogError(resp, codeBadParameter, "bad song page")

		return
	}

	songs := []Song{}

	if c.OpenSubsonic {
		for number := range c.Albums {
			songs = append(songs, CatalogSongs(number)...)
		}
	}

	from := min(offset, len(songs))

	page := songs[from : from+min(count, catalogPage, len(songs)-from)]

	WriteReply(resp, "searchResult3", map[string]any{"song": page})
}

// matches finds a search's results among the numbered albums.
//
// Parameters:
//   - text: the query in lower case.
//   - counts: the most results of each kind, by the parameter that names it.
//
// Returns:
//   - catalogResult: the artists, albums, and songs that match.
func (c Catalog) matches(text string, counts map[string]int) catalogResult {
	var result catalogResult

	for number := range c.Albums {
		artist := number / albumsPerArtist

		wanted := number%albumsPerArtist == 0 && len(result.Artist) < counts[countArtists]

		if wanted && strings.Contains("artist "+strconv.Itoa(artist), text) {
			result.Artist = append(result.Artist, catalogArtist{
				ID: artistIDPrefix + strconv.Itoa(artist), Name: "Artist " + strconv.Itoa(artist),
				AlbumCount: albumsPerArtist,
			})
		}

		album := catalogAlbum(number)
		if len(result.Album) < counts[countAlbums] && strings.Contains(strings.ToLower(album.Name), text) {
			result.Album = append(result.Album, album)
		}

		songs := CatalogSongs(number)
		for i := range songs {
			if len(result.Song) < counts[countSongs] && strings.Contains(strings.ToLower(songs[i].Title), text) {
				result.Song = append(result.Song, songs[i])
			}
		}
	}

	return result
}

// number reads the number in an album ID such as al3.
//
// Parameters:
//   - id: the ID.
//
// Returns:
//   - int: the number.
//   - bool: whether the ID is that of a numbered album on the server.
func (c Catalog) number(id string) (int, bool) {
	digits, ok := strings.CutPrefix(id, albumIDPrefix)
	number, err := strconv.Atoi(digits)

	return number, ok && err == nil && number >= 0 && number < c.Albums
}

// ping answers a ping, reporting the OpenSubsonic extensions when the catalog says so.
//
// Parameters:
//   - resp: the response.
func (c Catalog) ping(resp http.ResponseWriter, _ url.Values) {
	raw, err := json.Marshal(map[string]any{"subsonic-response": map[string]any{
		"status": "ok", "version": "1.16.1", "type": "navidrome", "serverVersion": "0.53",
		"openSubsonic": c.OpenSubsonic,
	}})
	if err != nil {
		http.Error(resp, err.Error(), http.StatusInternalServerError)

		return
	}

	resp.Header().Set("Content-Type", "application/json")

	_, _ = resp.Write(raw) //nolint:errcheck // A client that hung up needs no answer.
}

// scanStatus answers getScanStatus as Navidrome does. It says whether a scan runs, how many songs
// the catalog has, and when its last scan ended.
//
// Parameters:
//   - resp: the response.
func (c Catalog) scanStatus(resp http.ResponseWriter, _ url.Values) {
	WriteReply(resp, "scanStatus", map[string]any{
		"scanning": c.Scanning, "count": c.Albums * songsPerAlbum, "lastScan": CatalogScanned,
	})
}

// scrobble answers a play report for a numbered album's song, or error 70 for any other song.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) scrobble(resp http.ResponseWriter, query url.Values) {
	id, isSong := strings.CutPrefix(query.Get("id"), songIDPrefix)
	album, _, _ := strings.Cut(id, "-")

	if _, ok := c.number(albumIDPrefix + album); !ok || !isSong {
		catalogError(resp, codeNotFound, "Song not found")

		return
	}

	WriteReply(resp, "scrobbled", map[string]any{})
}

// search answers search3 with the artists, albums, and songs whose names contain the query in any
// case, up to each count. It refuses a call without every count, which servers read as 20.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) search(resp http.ResponseWriter, query url.Values) {
	if query.Get("query") == allSongsQuery {
		c.everySong(resp, query)

		return
	}

	counts := make(map[string]int, len(searchCounts))

	for _, name := range searchCounts {
		count, err := strconv.Atoi(query.Get(name))
		if err != nil {
			catalogError(resp, codeBadParameter, "missing "+name)

			return
		}

		counts[name] = count
	}

	WriteReply(resp, "searchResult3", c.matches(strings.ToLower(query.Get("query")), counts))
}

// tokenInfo answers tokenInfo with [ServerUser], the user the API key belongs to. A plain Subsonic server does
// not have the method.
//
// Parameters:
//   - resp: the response.
func (c Catalog) tokenInfo(resp http.ResponseWriter, _ url.Values) {
	if !c.OpenSubsonic {
		catalogError(resp, codeGeneric, "Unknown method")

		return
	}

	WriteReply(resp, "tokenInfo", map[string]any{"username": ServerUser})
}

// WriteReply writes a Subsonic response with one result, or with the error when the result's name
// is "error". A result that cannot be encoded gets a server error instead.
//
// Parameters:
//   - resp: the response.
//   - name: the result's name, such as albumList2.
//   - result: the result.
func WriteReply(resp http.ResponseWriter, name string, result any) {
	body := map[string]any{"status": "ok", name: result}
	if name == replyError {
		body["status"] = "failed"
	}

	raw, err := json.Marshal(map[string]any{"subsonic-response": body})
	if err != nil {
		http.Error(resp, err.Error(), http.StatusInternalServerError)

		return
	}

	resp.Header().Set("Content-Type", "application/json")

	_, _ = resp.Write(raw) //nolint:errcheck // A client that hung up needs no answer.
}

// catalogError writes a Subsonic failure.
//
// Parameters:
//   - resp: the response.
//   - code: the Subsonic error code.
//   - message: what failed.
func catalogError(resp http.ResponseWriter, code int, message string) {
	WriteReply(resp, replyError, map[string]any{"code": code, "message": message})
}
