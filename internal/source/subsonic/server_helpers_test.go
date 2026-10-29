// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"encoding/json"
	"errors"
	"io"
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

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// fakeCatalog is what a fake Subsonic server holds. Its albums are numbered from 0, the newest
// first, or are the albums of a list. Each artist has two numbered albums, and each album has
// two songs.
type fakeCatalog struct {
	// list, when set, holds the server's albums, the newest first, in place of numbered ones.
	// Searches and album tracks still cover the numbered albums only.
	list []Album
	// albums is how many numbered albums the server holds.
	albums int
	// total makes getAlbumList2 send the x-total-count header, as Navidrome does.
	total bool
	// openSubsonic makes the ping report the OpenSubsonic extensions. It also makes search3 answer
	// the query that matches everything with every song, as OpenSubsonic servers do.
	openSubsonic bool
}

// serverKey is the source key of the Subsonic server the tests connect to.
const serverKey = "subsonic:3"

var (
	// fakeAdded is when the fake server added every album.
	fakeAdded = time.Date(2024, time.May, 1, 10, 0, 0, 0, time.UTC)
	// fakeFormat is the format of every song on the fake server, a 16-bit FLAC at 44.1 kHz
	// and 1,011 kbps.
	fakeFormat = media.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011}
	// fakeGain is the gain data of every song on the fake server, from its replayGain.
	fakeGain = media.Gain{
		TrackGain: -7.1, TrackPeak: 0.98, AlbumGain: -6.5, AlbumPeak: 1,
		TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
	}
)

// connected starts a fake server holding catalog and connects to it, through a client
// that counts requests.
//
// Parameters:
//   - t: the test.
//   - catalog: what the server holds.
//
// Returns:
//   - *server: the connected server, keyed subsonic:3.
//   - *counter: the requests sent.
func connected(t *testing.T, catalog fakeCatalog) (*server, *counter) {
	t.Helper()

	return connectedWithKey(t, catalog, testKey)
}

// connectedWithKey starts a fake server holding catalog and connects to it with key,
// through a client that counts requests. The server takes only the API key key-123.
//
// Parameters:
//   - t: the test.
//   - catalog: what the server holds.
//   - key: the API key to connect with.
//
// Returns:
//   - *server: the connected server, keyed subsonic:3.
//   - *counter: the requests sent.
func connectedWithKey(t *testing.T, catalog fakeCatalog, key string) (*server, *counter) {
	t.Helper()

	fake := httptest.NewServer(http.HandlerFunc(catalog.serve))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: fake.URL, Server: "navidrome", ID: 3}

	server, err := newServer(&acct, map[string]secrets.Secret{"apikey": secrets.New(key)}, client)
	require.NoError(t, err)

	return server, count
}

// serve answers one request the way a Subsonic server would.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (c fakeCatalog) serve(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	if query.Get("apiKey") != testKey {
		writeReply(w, "error", map[string]any{"code": 40, "message": "Wrong username or password"})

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
			writeReply(w, "error", map[string]any{"code": 70, "message": "Album not found"})

			return
		}

		album := struct {
			Album

			Song []Song `json:"song"`
		}{Album: fakeAlbum(number), Song: fakeSongs(number)}

		writeReply(w, "album", album)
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
func (c fakeCatalog) scrobble(w http.ResponseWriter, query url.Values) {
	id, isSong := strings.CutPrefix(query.Get("id"), "s")
	album, _, _ := strings.Cut(id, "-")

	if _, ok := c.number("al"+album, "al", c.albums); !ok || !isSong {
		writeReply(w, "error", map[string]any{"code": 70, "message": "Song not found"})

		return
	}

	writeReply(w, "scrobbled", map[string]any{})
}

// artistIndex answers getArtists with every artist, two to an index group, as a server groups
// them under their initials.
//
// Parameters:
//   - w: the response.
func (c fakeCatalog) artistIndex(w http.ResponseWriter) {
	artists := (c.albums + 1) / 2
	groups := make([]map[string]any, 0, (artists+1)/2)

	for first := 0; first < artists; first += 2 {
		group := make([]Artist, 0, 2)

		for number := first; number < min(first+2, artists); number++ {
			group = append(group, Artist{
				ID: "ar" + strconv.Itoa(number), Name: "Artist " + strconv.Itoa(number),
				AlbumCount: min(2, c.albums-number*2),
			})
		}

		groups = append(groups, map[string]any{"name": strconv.Itoa(first), "artist": group})
	}

	writeReply(w, "artists", map[string]any{"index": groups})
}

// everySong answers search3 with the query that matches everything. As an OpenSubsonic server,
// it answers with one page of every song by songOffset and songCount, in album order and at
// most 500 at a time. As any other server, it answers with no songs, as plain Subsonic servers
// may. It refuses a call that asks for artists or albums too.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c fakeCatalog) everySong(w http.ResponseWriter, query url.Values) {
	offset, offsetErr := strconv.Atoi(query.Get("songOffset"))
	count, countErr := strconv.Atoi(query.Get("songCount"))

	if offsetErr != nil || countErr != nil || offset < 0 || count < 1 || query.Get("artistCount") != "0" ||
		query.Get("albumCount") != "0" {
		writeReply(w, "error", map[string]any{"code": 10, "message": "bad song page"})

		return
	}

	songs := []Song{}

	if c.openSubsonic {
		for number := range c.albums {
			songs = append(songs, fakeSongs(number)...)
		}
	}

	from := min(offset, len(songs))

	writeReply(w, "searchResult3", map[string]any{"song": songs[from : from+min(count, subsonicPage, len(songs)-from)]})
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
func (c fakeCatalog) number(id, prefix string, count int) (int, bool) {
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
func (c fakeCatalog) search(w http.ResponseWriter, query url.Values) {
	if query.Get("query") == `""` {
		c.everySong(w, query)

		return
	}

	text := strings.ToLower(query.Get("query"))
	counts := make([]int, 0, 3)

	for _, name := range []string{"artistCount", "albumCount", "songCount"} {
		count, err := strconv.Atoi(query.Get(name))
		if err != nil {
			writeReply(w, "error", map[string]any{"code": 10, "message": "missing " + name})

			return
		}

		counts = append(counts, count)
	}

	var result struct {
		Artist []Artist `json:"artist"`
		Album  []Album  `json:"album"`
		Song   []Song   `json:"song"`
	}

	for number := range c.albums {
		if number%2 == 0 && len(result.Artist) < counts[0] && strings.Contains("artist "+strconv.Itoa(number/2), text) {
			result.Artist = append(result.Artist, Artist{
				ID: "ar" + strconv.Itoa(number/2), Name: "Artist " + strconv.Itoa(number/2), AlbumCount: 2,
			})
		}

		if album := fakeAlbum(number); len(result.Album) < counts[1] && strings.Contains(strings.ToLower(album.Name), text) {
			result.Album = append(result.Album, album)
		}

		for _, song := range fakeSongs(number) {
			if len(result.Song) < counts[2] && strings.Contains(strings.ToLower(song.Title), text) {
				result.Song = append(result.Song, song)
			}
		}
	}

	writeReply(w, "searchResult3", result)
}

// ping answers a ping, reporting the OpenSubsonic extensions when the catalog says so.
//
// Parameters:
//   - w: the response.
func (c fakeCatalog) ping(w http.ResponseWriter) {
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

// fakeAlbum returns the album with the given number.
//
// Parameters:
//   - number: the album's number, 0 for the newest.
//
// Returns:
//   - Album: the album.
func fakeAlbum(number int) Album {
	return Album{
		ID: fakeAlbumID(number), Name: "Album " + strconv.Itoa(number), Artist: "Artist " + strconv.Itoa(number/2),
		ArtistID: "ar" + strconv.Itoa(number/2), Genre: "Trip Hop", Created: "2024-05-01T10:00:00Z", Year: 2000,
		SongCount: 2, Duration: 120, PlayCount: number % 3,
	}
}

// fakeAlbumID returns the ID of the album with the given number, which its songs name as
// their album.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - string: the ID, such as al3.
func fakeAlbumID(number int) string {
	return "al" + strconv.Itoa(number)
}

// fakeSongs returns the songs of the album with the given number, in track order.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - []Song: the songs.
func fakeSongs(number int) []Song {
	songs := make([]Song, 0, 2)

	for track := 1; track <= 2; track++ {
		id := strconv.Itoa(number) + "-" + strconv.Itoa(track)

		songs = append(songs, Song{
			ID: "s" + id, Title: "Song " + id, Album: "Album " + strconv.Itoa(number), AlbumID: fakeAlbumID(number),
			Artist: "Artist " + strconv.Itoa(number/2), Genre: "Trip Hop", Suffix: "flac", Duration: 60, Track: track,
			DiscNumber: 1, Year: 2000, BitDepth: 16, SamplingRate: 44100, BitRate: 1011,
			ReplayGain: ReplayGain{TrackGain: new(-7.1), AlbumGain: new(-6.5), TrackPeak: new(0.98), AlbumPeak: new(1.0)},
		})
	}

	return songs
}

// writeReply writes a Subsonic response holding one result, or the error when name is error.
// A result that cannot be encoded gets a server error instead.
//
// Parameters:
//   - w: the response.
//   - name: the result's name, such as albumList2.
//   - result: the result.
func writeReply(w http.ResponseWriter, name string, result any) {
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

// counter is an HTTP transport that counts requests by path before sending them on, so tests
// can check what an operation costs the server. It fails the requests to the paths it is told
// to refuse, as a server that went away mid-operation would.
type counter struct {
	// next sends the requests.
	next http.RoundTripper
	// paths counts the requests by URL path.
	paths map[string]int
	// queries keeps the query string of every request, by URL path, in order.
	queries map[string][]string
	// refused holds the URL paths whose requests fail.
	refused map[string]bool
	// mu guards paths, queries and refused.
	mu sync.Mutex
}

// RoundTrip counts a request, then fails it when its path is refused or sends it on.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the refusal or the transport failure.
func (c *counter) RoundTrip(req *http.Request) (*http.Response, error) {
	c.mu.Lock()
	c.paths[req.URL.Path]++
	c.queries[req.URL.Path] = append(c.queries[req.URL.Path], req.URL.RawQuery)
	refused := c.refused[req.URL.Path]
	c.mu.Unlock()

	if refused {
		if req.Body != nil {
			_ = req.Body.Close()
		}

		return nil, errors.New("connection refused")
	}

	return c.next.RoundTrip(req)
}

// calls returns how many requests went to path.
//
// Parameters:
//   - path: the URL path.
//
// Returns:
//   - int: the count.
func (c *counter) calls(path string) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.paths[path]
}

// refuse makes the requests to path fail from now on.
//
// Parameters:
//   - path: the URL path.
func (c *counter) refuse(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.refused[path] = true
}

// sent returns the query strings of the requests that went to path, in order.
//
// Parameters:
//   - path: the URL path.
//
// Returns:
//   - []string: the query strings.
func (c *counter) sent(path string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]string(nil), c.queries[path]...)
}

// total returns how many requests were sent.
//
// Returns:
//   - int: the count.
func (c *counter) total() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	sum := 0
	for _, count := range c.paths {
		sum += count
	}

	return sum
}

// testKey is the API key the fake server accepts.
const testKey = "key-123"

// countingClient returns an HTTP client for remote sources that counts its requests.
//
// Returns:
//   - *http.Client: the client.
//   - *counter: the counts.
func countingClient() (*http.Client, *counter) {
	client := httpx.NewClient()
	count := &counter{
		next: client.Transport, paths: map[string]int{}, queries: map[string][]string{}, refused: map[string]bool{},
		mu: sync.Mutex{},
	}

	client.Transport = count

	return client, count
}

// coverArt answers getCoverArt with the cover of a numbered album at the size asked for. It
// answers an empty image for the album named empty, and the server's not found error for
// anything else.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c fakeCatalog) coverArt(w http.ResponseWriter, query url.Values) {
	id := query.Get("id")

	if id == "empty" {
		w.Header().Set("Content-Type", "image/png")

		return
	}

	if _, ok := c.number(id, "al", c.albums); !ok || query.Get("size") != strconv.Itoa(source.ArtSize) {
		writeReply(w, "error", map[string]any{"code": 70, "message": "Cover art not found"})

		return
	}

	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(fakeCover(id))
}

// fakeCover returns the bytes a fake server sends as the cover of the album with id: the start
// of a PNG file and the ID, so each album's cover differs. The servers never decode it.
//
// Parameters:
//   - id: the album's ID.
//
// Returns:
//   - []byte: the cover.
func fakeCover(id string) []byte {
	return []byte("\x89PNG\r\n\x1a\n" + id)
}

// numbered returns the IDs of the albums numbered from first up to end, such as al3.
//
// Parameters:
//   - prefix: the IDs' prefix.
//   - first: the first number.
//   - end: the number after the last.
//
// Returns:
//   - []string: the IDs.
func numbered(prefix string, first, end int) []string {
	out := make([]string, 0, end-first)

	for number := first; number < end; number++ {
		out = append(out, prefix+strconv.Itoa(number))
	}

	return out
}

// refs returns the refs of albums, in order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the refs, empty when there are no albums.
func refs(albums []media.Album) []string {
	out := make([]string, 0, len(albums))

	for i := range albums {
		out = append(out, albums[i].Ref)
	}

	return out
}

// artistRefs returns the refs of artists, in order.
//
// Parameters:
//   - artists: the artists.
//
// Returns:
//   - []string: the refs, empty when there are no artists.
func artistRefs(artists []media.Artist) []string {
	out := make([]string, 0, len(artists))

	for i := range artists {
		out = append(out, artists[i].Ref)
	}

	return out
}

// trackRefs returns the refs of tracks, in order.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []string: the refs, empty when there are no tracks.
func trackRefs(tracks []media.Track) []string {
	out := make([]string, 0, len(tracks))

	for i := range tracks {
		out = append(out, tracks[i].Ref)
	}

	return out
}

// checkArt fetches the cover of each case's album from fetcher and checks the result.
//
// Parameters:
//   - t: the test.
//   - fetcher: the server.
//   - cases: the albums and what each fetch gives.
func checkArt(t *testing.T, fetcher source.ArtFetcher, cases []artCase) {
	t.Helper()

	for _, tt := range cases {
		body, mediaType, err := fetcher.Art(t.Context(), tt.album)

		if tt.wantErr != nil {
			require.ErrorIs(t, err, tt.wantErr, tt.album)
			assert.Equal(t, tt.noArt, errors.Is(err, source.ErrNoArt), tt.album)
			assert.Nil(t, body, tt.album)

			continue
		}

		require.NoError(t, err, tt.album)

		cover, err := io.ReadAll(body)
		require.NoError(t, err)
		require.NoError(t, body.Close())
		assert.Equal(t, tt.want, cover, tt.album)
		assert.Equal(t, tt.wantType, mediaType, tt.album)
	}
}

// artCase is one album whose cover a test fetches, and what the fetch gives.
type artCase struct {
	// wantErr is the failure the fetch matches, or nil.
	wantErr error
	// album is the album's Ref.
	album string
	// wantType is the media type of the cover on success.
	wantType string
	// want is the cover on success.
	want []byte
	// noArt reports whether the failure says the album has no cover art.
	noArt bool
}

// reportedAt is when the plays the report tests send started.
var reportedAt = time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC)
