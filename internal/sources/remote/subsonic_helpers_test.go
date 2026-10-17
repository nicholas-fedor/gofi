// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// subsonicCatalog is what a fake Subsonic server holds: albums numbered from 0, the newest
// first, two to an artist and two songs to an album, or the albums of a list.
type subsonicCatalog struct {
	// list, when set, holds the server's albums, the newest first, in place of numbered ones.
	// Searches and album tracks still cover the numbered albums only.
	list []subsonic.Album
	// albums is how many numbered albums the server holds.
	albums int
	// total makes getAlbumList2 send the x-total-count header, as Navidrome does.
	total bool
	// openSubsonic makes the ping report the OpenSubsonic extensions, and search3 answer the
	// query that matches everything with every song, as OpenSubsonic servers do.
	openSubsonic bool
}

// subsonicKey is the source key of the Subsonic server the tests connect to.
const subsonicKey = "navidrome:3"

var (
	// subsonicAdded is when the fake server added every album.
	subsonicAdded = time.Date(2024, time.May, 1, 10, 0, 0, 0, time.UTC)
	// subsonicFormat is the format of every song on the fake server, a 16-bit FLAC at 44.1 kHz
	// and 1,011 kbps.
	subsonicFormat = playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011}
	// subsonicGain is the gain data of every song on the fake server, from its replayGain.
	subsonicGain = playback.Gain{
		TrackGain: -7.1, TrackPeak: 0.98, AlbumGain: -6.5, AlbumPeak: 1,
		TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
	}
)

// subsonicBrowser starts a fake server holding catalog and connects to it, through a client
// that counts requests.
//
// Parameters:
//   - t: the test.
//   - catalog: what the server holds.
//
// Returns:
//   - *subsonicServer: the connected server, keyed [subsonicKey].
//   - *counter: the requests sent.
func subsonicBrowser(t *testing.T, catalog subsonicCatalog) (*subsonicServer, *counter) {
	t.Helper()

	return subsonicBrowserWithKey(t, catalog, testKey)
}

// subsonicBrowserWithKey starts a fake server holding catalog and connects to it with key,
// through a client that counts requests. The server takes only [testKey].
//
// Parameters:
//   - t: the test.
//   - catalog: what the server holds.
//   - key: the API key to connect with.
//
// Returns:
//   - *subsonicServer: the connected server, keyed [subsonicKey].
//   - *counter: the requests sent.
func subsonicBrowserWithKey(t *testing.T, catalog subsonicCatalog, key string) (*subsonicServer, *counter) {
	t.Helper()

	fake := httptest.NewServer(http.HandlerFunc(catalog.serve))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, Server: "navidrome", ID: 3}

	server, err := newSubsonicServer(&acct, map[string]secrets.Secret{"apikey": secrets.New(key)}, client)
	require.NoError(t, err)

	return server, count
}

// serve answers one request the way a Subsonic server would.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (c subsonicCatalog) serve(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	if query.Get("apiKey") != testKey {
		subsonicReply(w, "error", map[string]any{"code": 40, "message": "Wrong username or password"})

		return
	}

	switch r.URL.Path {
	case "/rest/ping":
		c.ping(w)
	case "/rest/getArtists":
		c.artistIndex(w)
	case "/rest/getAlbumList2":
		c.albumList(w, query)
	case "/rest/getAlbum":
		number, ok := c.number(query.Get("id"), "al", c.albums)
		if !ok {
			subsonicReply(w, "error", map[string]any{"code": 70, "message": "Album not found"})

			return
		}

		album := struct {
			subsonic.Album

			Song []subsonic.Song `json:"song"`
		}{Album: subsonicAlbum(number), Song: subsonicSongs(number)}

		subsonicReply(w, "album", album)
	case "/rest/getArtist":
		c.artist(w, query.Get("id"))
	case "/rest/getCoverArt":
		c.coverArt(w, query)
	case "/rest/search3":
		c.search(w, query)
	case "/rest/scrobble":
		c.scrobble(w, query)
	default:
		http.NotFound(w, r)
	}
}

// scrobble answers a play report for a numbered album's song, or error 70 for any other song.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c subsonicCatalog) scrobble(w http.ResponseWriter, query url.Values) {
	id, isSong := strings.CutPrefix(query.Get("id"), "s")
	album, _, _ := strings.Cut(id, "-")

	if _, ok := c.number("al"+album, "al", c.albums); !ok || !isSong {
		subsonicReply(w, "error", map[string]any{"code": 70, "message": "Song not found"})

		return
	}

	subsonicReply(w, "scrobbled", map[string]any{})
}

// artistIndex answers getArtists with every artist, two to an index group, as a server groups
// them under their initials.
//
// Parameters:
//   - w: the response.
func (c subsonicCatalog) artistIndex(w http.ResponseWriter) {
	artists := (c.albums + 1) / 2
	groups := make([]map[string]any, 0, (artists+1)/2)

	for first := 0; first < artists; first += 2 {
		group := make([]subsonic.Artist, 0, 2)

		for number := first; number < min(first+2, artists); number++ {
			group = append(group, subsonic.Artist{
				ID: "ar" + strconv.Itoa(number), Name: "Artist " + strconv.Itoa(number),
				AlbumCount: min(2, c.albums-number*2),
			})
		}

		groups = append(groups, map[string]any{"name": strconv.Itoa(first), "artist": group})
	}

	subsonicReply(w, "artists", map[string]any{"index": groups})
}

// everySong answers search3 with the query that matches everything: one page of every song by
// songOffset and songCount, in album order and at most 500 at a time, from an OpenSubsonic
// server, and no songs from any other, as plain Subsonic servers may answer. It refuses a call
// that asks for artists or albums too.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c subsonicCatalog) everySong(w http.ResponseWriter, query url.Values) {
	offset, offsetErr := strconv.Atoi(query.Get("songOffset"))
	count, countErr := strconv.Atoi(query.Get("songCount"))

	if offsetErr != nil || countErr != nil || offset < 0 || count < 1 || query.Get("artistCount") != "0" ||
		query.Get("albumCount") != "0" {
		subsonicReply(w, "error", map[string]any{"code": 10, "message": "bad song page"})

		return
	}

	songs := []subsonic.Song{}

	if c.openSubsonic {
		for number := range c.albums {
			songs = append(songs, subsonicSongs(number)...)
		}
	}

	from := min(offset, len(songs))

	subsonicReply(w, "searchResult3", map[string]any{"song": songs[from : from+min(count, subsonicPage, len(songs)-from)]})
}

// number reads the number in an ID such as al3.
//
// Parameters:
//   - id: the ID.
//   - prefix: the ID's prefix.
//   - count: how many items of the kind there are.
//
// Returns:
//   - int: the number.
//   - bool: whether the ID names an item the server holds.
func (c subsonicCatalog) number(id, prefix string, count int) (int, bool) {
	digits, ok := strings.CutPrefix(id, prefix)
	number, err := strconv.Atoi(digits)

	return number, ok && err == nil && number >= 0 && number < count
}

// search answers search3 with the artists, albums and songs whose names contain the query in
// any case, up to each count. It refuses a call without every count, which servers read as 20.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c subsonicCatalog) search(w http.ResponseWriter, query url.Values) {
	if query.Get("query") == `""` {
		c.everySong(w, query)

		return
	}

	text := strings.ToLower(query.Get("query"))
	counts := make([]int, 0, 3)

	for _, name := range []string{"artistCount", "albumCount", "songCount"} {
		count, err := strconv.Atoi(query.Get(name))
		if err != nil {
			subsonicReply(w, "error", map[string]any{"code": 10, "message": "missing " + name})

			return
		}

		counts = append(counts, count)
	}

	var result struct {
		Artist []subsonic.Artist `json:"artist"`
		Album  []subsonic.Album  `json:"album"`
		Song   []subsonic.Song   `json:"song"`
	}

	for number := range c.albums {
		if number%2 == 0 && len(result.Artist) < counts[0] && strings.Contains("artist "+strconv.Itoa(number/2), text) {
			result.Artist = append(result.Artist, subsonic.Artist{
				ID: "ar" + strconv.Itoa(number/2), Name: "Artist " + strconv.Itoa(number/2), AlbumCount: 2,
			})
		}

		if album := subsonicAlbum(number); len(result.Album) < counts[1] && strings.Contains(strings.ToLower(album.Name), text) {
			result.Album = append(result.Album, album)
		}

		for _, song := range subsonicSongs(number) {
			if len(result.Song) < counts[2] && strings.Contains(strings.ToLower(song.Title), text) {
				result.Song = append(result.Song, song)
			}
		}
	}

	subsonicReply(w, "searchResult3", result)
}

// ping answers a ping, reporting the OpenSubsonic extensions when the catalog says so.
//
// Parameters:
//   - w: the response.
func (c subsonicCatalog) ping(w http.ResponseWriter) {
	raw, err := json.Marshal(map[string]any{"subsonic-response": map[string]any{
		"status": "ok", "version": "1.16.1", "type": "navidrome", "serverVersion": "0.53",
		"openSubsonic": c.openSubsonic,
	}})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

// subsonicAlbum returns the album with the given number.
//
// Parameters:
//   - number: the album's number, 0 for the newest.
//
// Returns:
//   - subsonic.Album: the album.
func subsonicAlbum(number int) subsonic.Album {
	return subsonic.Album{
		ID: subsonicAlbumID(number), Name: "Album " + strconv.Itoa(number), Artist: "Artist " + strconv.Itoa(number/2),
		ArtistID: "ar" + strconv.Itoa(number/2), Genre: "Trip Hop", Created: "2024-05-01T10:00:00Z", Year: 2000,
		SongCount: 2, Duration: 120, PlayCount: number % 3,
	}
}

// subsonicAlbumID returns the ID of the album with the given number, which its songs name as
// their album.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - string: the ID, such as al3.
func subsonicAlbumID(number int) string {
	return "al" + strconv.Itoa(number)
}

// subsonicSongs returns the songs of the album with the given number, in track order.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - []subsonic.Song: the songs.
func subsonicSongs(number int) []subsonic.Song {
	songs := make([]subsonic.Song, 0, 2)

	for track := 1; track <= 2; track++ {
		id := strconv.Itoa(number) + "-" + strconv.Itoa(track)

		songs = append(songs, subsonic.Song{
			ID: "s" + id, Title: "Song " + id, Album: "Album " + strconv.Itoa(number), AlbumID: subsonicAlbumID(number),
			Artist: "Artist " + strconv.Itoa(number/2), Genre: "Trip Hop", Suffix: "flac", Duration: 60, Track: track,
			DiscNumber: 1, Year: 2000, BitDepth: 16, SamplingRate: 44100, BitRate: 1011,
			ReplayGain: subsonic.ReplayGain{TrackGain: new(-7.1), AlbumGain: new(-6.5), TrackPeak: new(0.98), AlbumPeak: new(1.0)},
		})
	}

	return songs
}

// subsonicReply writes a Subsonic response holding one result, or the error when name is error.
// A result that cannot be encoded gets a server error instead.
//
// Parameters:
//   - w: the response.
//   - name: the result's name, such as albumList2.
//   - result: the result.
func subsonicReply(w http.ResponseWriter, name string, result any) {
	body := map[string]any{"status": "ok", name: result}
	if name == "error" {
		body["status"] = "failed"
	}

	raw, err := json.Marshal(map[string]any{"subsonic-response": body})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}
