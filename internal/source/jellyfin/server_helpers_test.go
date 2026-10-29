// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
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
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// fakeCatalog is what a fake Jellyfin server holds for its one user. Its albums are numbered
// from 0, the newest first. Each album artist has two albums, and each album has two tracks.
type fakeCatalog struct {
	// albums is how many albums the user has.
	albums int
}

// The fake Jellyfin server's user, and the source key of the server the tests connect to.
const (
	// serverUserID is the user's ID.
	serverUserID = "user-1"
	// serverToken is the access token the server accepts.
	serverToken = "tok-1"
	// serverKey is the source key of the connected server.
	serverKey = "jellyfin:7"
)

var (
	// fakeAdded is when the fake server added every album.
	fakeAdded = time.Date(2024, time.May, 1, 10, 0, 0, 0, time.UTC)
	// fakeFormat is the format of every track on the fake server, as its streams give it: a
	// 24-bit FLAC at 96 kHz and 2,304 kbps.
	fakeFormat = media.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 2304}
	// fakeGain is the gain data of every track on the fake server: its own normalization
	// gain and its album's. It holds no peaks, which the server does not send.
	fakeGain = media.Gain{TrackGain: -7.1, AlbumGain: -6.5, TrackGainKnown: true, AlbumGainKnown: true}
)

// connected starts a fake server holding catalog and connects to it with token, through
// a client that counts requests.
//
// Parameters:
//   - t: the test.
//   - catalog: what the server holds.
//   - token: the access token to connect with.
//
// Returns:
//   - *server: the connected server, keyed jellyfin:7.
//   - *counter: the requests sent.
func connected(t *testing.T, catalog fakeCatalog, token string) (*server, *counter) {
	t.Helper()

	fake := httptest.NewServer(http.HandlerFunc(catalog.serve))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: fake.URL, ID: 7,
		Extra: map[string]string{ExtraUser: serverUserID, ExtraDevice: "device-1"},
	}

	server, err := newServer(&acct, map[string]secrets.Secret{FieldToken: secrets.New(token)}, client, streamContainers)
	require.NoError(t, err)

	return server, count
}

// jellyfinFixture opens a database and adds one Jellyfin source for the server at url, as gofi
// source add jellyfin would. The source is signed in as user-1 with token.
//
// Parameters:
//   - t: the test.
//   - url: the server address.
//   - token: the stored access token.
//
// Returns:
//   - *store.Store: the database.
//   - *secretstest.Memory: the secrets store.
//   - accounts.Account: the source.
func jellyfinFixture(t *testing.T, url, token string) (*store.Store, *secretstest.Memory, accounts.Account) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: url, Server: accounts.KindJellyfin,
		Extra: map[string]string{ExtraUser: serverUserID, ExtraDevice: "device-1"},
	}

	added, err := accounts.Add(t.Context(), db, creds, &acct, map[string]secrets.Secret{
		FieldToken: secrets.New(token),
	})
	require.NoError(t, err)

	return db, creds, added
}

// serve answers one request the way Jellyfin would, for the token in the Authorization header
// only.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (c fakeCatalog) serve(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	switch {
	case !strings.Contains(r.Header.Get("Authorization"), `Token="`+serverToken+`"`):
		w.WriteHeader(http.StatusUnauthorized)
	case r.URL.Path == "/System/Info":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ServerName":"den","Version":"10.10.3"}`))
	case strings.HasSuffix(r.URL.Path, "/Images/Primary"):
		// Images are not per user, so the request names none.
		c.primaryImage(w, r)
	case strings.HasPrefix(r.URL.Path, "/Sessions/Playing/"):
		// Play reports name the item in the body, and the session is the token's.
		c.playReport(w, r)
	case query.Get("userId") != serverUserID:
		http.Error(w, "unknown user", http.StatusBadRequest)
	case r.URL.Path == "/Artists/AlbumArtists" && query.Has("searchTerm"):
		c.reply(w, query, c.matches(query, c.artistItems()), 0)
	case r.URL.Path == "/Artists/AlbumArtists":
		c.page(w, query, "SortName", c.artistItems())
	case r.URL.Path == "/Items" && query.Get("IncludeItemTypes") == "MusicAlbum" && query.Has("searchTerm"):
		c.reply(w, query, c.matches(query, c.albumItems("")), 0)
	case r.URL.Path == "/Items" && query.Get("IncludeItemTypes") == "MusicAlbum":
		c.albumPage(w, query)
	case r.URL.Path == "/Items" && query.Get("IncludeItemTypes") == "Audio" && query.Has("searchTerm"):
		c.reply(w, query, c.matches(query, c.trackItems(-1)), 0)
	case r.URL.Path == "/Items" && query.Get("IncludeItemTypes") == "Audio" && query.Has("ParentId"):
		number, err := strconv.Atoi(strings.TrimPrefix(query.Get("ParentId"), "j"))
		if err != nil || number < 0 || number >= c.albums {
			http.NotFound(w, r)

			return
		}

		c.reply(w, query, c.trackItems(number), 0)
	case r.URL.Path == "/Items" && query.Get("IncludeItemTypes") == "Audio":
		c.page(w, query, "AlbumArtist,Album,ParentIndexNumber,IndexNumber,SortName", c.trackItems(-1))
	case strings.HasPrefix(r.URL.Path, "/UserPlayedItems/") && query.Get("datePlayed") != "":
		c.known(w, strings.TrimPrefix(r.URL.Path, "/UserPlayedItems/"))
	default:
		http.NotFound(w, r)
	}
}

// albumPage answers one page of the user's albums, or one album artist's, in the order the
// request's SortBy and SortOrder name. The orders are:
//   - added, which is the order of the albums' numbers.
//   - by name.
//   - by album artist and name.
//   - by year and name.
//   - by play count, most first, and name.
//   - a new random order on every call.
//
// Names compare as bytes, so Album 10 sorts before Album 2. An album's play count is its number
// modulo 3. It answers 400 for any other order.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c fakeCatalog) albumPage(w http.ResponseWriter, query url.Values) {
	albums := c.albumItems(query.Get("AlbumArtistIds"))
	plays := func(item *Item) int {
		number, _ := strconv.Atoi(strings.TrimPrefix(item.ID, "j"))

		return number % 3
	}
	byName := func(a, b Item) int { return strings.Compare(a.Name, b.Name) }

	switch query.Get("SortBy") + " " + query.Get("SortOrder") {
	case "DateCreated,SortName Descending,Ascending":
	case "SortName Ascending":
		slices.SortStableFunc(albums, byName)
	case "AlbumArtist,SortName Ascending,Ascending":
		slices.SortStableFunc(albums, func(a, b Item) int {
			return cmp.Or(strings.Compare(a.AlbumArtist, b.AlbumArtist), byName(a, b))
		})
	case "ProductionYear,SortName Ascending,Ascending":
		slices.SortStableFunc(albums, func(a, b Item) int {
			return cmp.Or(cmp.Compare(a.ProductionYear, b.ProductionYear), byName(a, b))
		})
	case "PlayCount,SortName Descending,Ascending":
		slices.SortStableFunc(albums, func(a, b Item) int { return cmp.Or(cmp.Compare(plays(&b), plays(&a)), byName(a, b)) })
	case "Random Ascending":
		rand.Shuffle(len(albums), func(i, j int) { albums[i], albums[j] = albums[j], albums[i] })
	default:
		http.Error(w, "unknown sort", http.StatusBadRequest)

		return
	}

	c.page(w, query, query.Get("SortBy"), albums)
}

// albumItems returns the user's albums, the newest first, or only those of one album artist.
//
// Parameters:
//   - artistID: the album artist's ID, or "" for every album.
//
// Returns:
//   - []Item: the albums.
func (c fakeCatalog) albumItems(artistID string) []Item {
	albums := make([]Item, 0, c.albums)

	for number := range c.albums {
		artist := NameID{ID: "r" + strconv.Itoa(number/2), Name: "Artist " + strconv.Itoa(number/2)}
		if artistID != "" && artist.ID != artistID {
			continue
		}

		albums = append(albums, Item{
			ID: fakeAlbumID(number), Name: "Album " + strconv.Itoa(number), AlbumArtist: artist.Name,
			AlbumArtists: []NameID{artist}, ProductionYear: 2001, Genres: []string{"Trip Hop", "Dub"},
			DateCreated: "2024-05-01T10:00:00.0000000Z", RunTimeTicks: int64(2 * time.Minute / 100),
		})
	}

	return albums
}

// artistItems returns the user's album artists.
//
// Returns:
//   - []Item: the artists.
func (c fakeCatalog) artistItems() []Item {
	artists := make([]Item, 0, (c.albums+1)/2)

	for number := range (c.albums + 1) / 2 {
		artists = append(artists, Item{ID: "r" + strconv.Itoa(number), Name: "Artist " + strconv.Itoa(number)})
	}

	return artists
}

// matches returns up to the search's limit of items whose names contain its term in any case.
//
// Parameters:
//   - query: the request parameters, with searchTerm and Limit.
//   - items: the items to search.
//
// Returns:
//   - []Item: the matches.
func (c fakeCatalog) matches(query url.Values, items []Item) []Item {
	term := strings.ToLower(query.Get("searchTerm"))
	limit, _ := strconv.Atoi(query.Get("Limit"))

	found := make([]Item, 0, len(items))

	for i := range items {
		if len(found) < limit && strings.Contains(strings.ToLower(items[i].Name), term) {
			found = append(found, items[i])
		}
	}

	return found
}

// page answers one page of a listing with the listing's total. It answers 400 for a request
// without a page that counts its total or with a sort other than the listing's.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
//   - sortBy: the sort the listing is in, the only one it accepts.
//   - items: the whole listing, in its order.
func (c fakeCatalog) page(w http.ResponseWriter, query url.Values, sortBy string, items []Item) {
	start, startErr := strconv.Atoi(query.Get("StartIndex"))
	limit, limitErr := strconv.Atoi(query.Get("Limit"))

	if startErr != nil || limitErr != nil || start < 0 || limit < 1 || query.Get("SortBy") != sortBy ||
		query.Get("EnableTotalRecordCount") != "true" {
		http.Error(w, "bad page", http.StatusBadRequest)

		return
	}

	from := min(start, len(items))

	c.reply(w, query, items[from:from+min(limit, len(items)-from)], len(items))
}

// reply writes a listing, or a server error when it cannot be encoded. Like Jellyfin, it
// leaves out the genres, added dates and streams the request's Fields do not ask for.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
//   - items: the listed items, which reply changes.
//   - total: the listing's total.
func (c fakeCatalog) reply(w http.ResponseWriter, query url.Values, items []Item, total int) {
	fields := strings.Split(query.Get("Fields"), ",")

	for i := range items {
		if !slices.Contains(fields, "Genres") {
			items[i].Genres = nil
		}

		if !slices.Contains(fields, "DateCreated") {
			items[i].DateCreated = ""
		}

		if !slices.Contains(fields, "MediaStreams") {
			items[i].MediaStreams = nil
		}
	}

	raw, err := json.Marshal(map[string]any{"Items": items, "TotalRecordCount": total})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

// fakeAlbumID returns the item ID of the album with the given number, which its tracks name
// as their album.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - string: the ID, such as j3.
func fakeAlbumID(number int) string {
	return "j" + strconv.Itoa(number)
}

// trackItems returns an album's tracks in order, or every album's.
//
// Parameters:
//   - number: the album's number, or -1 for every album.
//
// Returns:
//   - []Item: the tracks.
func (c fakeCatalog) trackItems(number int) []Item {
	tracks := make([]Item, 0, 2*c.albums)

	for album := range c.albums {
		if number >= 0 && album != number {
			continue
		}

		for track := 1; track <= 2; track++ {
			id := strconv.Itoa(album) + "-" + strconv.Itoa(track)

			tracks = append(tracks, Item{
				ID: "t" + id, Name: "Song " + id, Album: "Album " + strconv.Itoa(album), AlbumID: fakeAlbumID(album),
				AlbumArtist: "Artist " + strconv.Itoa(album/2), Artists: []string{"Artist " + strconv.Itoa(album/2)},
				Container: "flac", RunTimeTicks: int64(time.Minute / 100), IndexNumber: track, ParentIndexNumber: 1,
				ProductionYear: 2001, Genres: []string{"Trip Hop"}, MediaStreams: []MediaStream{
					{Type: "Audio", Codec: "flac", BitDepth: 24, SampleRate: 96000, BitRate: 2304123},
				},
				NormalizationGain: new(-7.1), AlbumNormalizationGain: new(-6.5),
			})
		}
	}

	return tracks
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

// openStore opens an empty database in the test's directory, closed when the test ends.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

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

// primaryImage answers an album's primary image when the request asks for at most
// [source.ArtSize] pixels a side, and 404 for an item the user does not have.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (c fakeCatalog) primaryImage(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/Items/"), "/Images/Primary")
	number, err := strconv.Atoi(strings.TrimPrefix(id, "j"))
	query := r.URL.Query()

	if err != nil || number < 0 || number >= c.albums || query.Get("maxWidth") != strconv.Itoa(source.ArtSize) {
		http.NotFound(w, r)

		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(fakeCover(id))
}

// playReport answers a progress or stop report that names a track and its position. Jellyfin
// needs the position for a stop to count no play. It answers 400 for a report that names no
// track or no position.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (c fakeCatalog) playReport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ItemID        string `json:"ItemId"`        //nolint:tagliatelle // The Jellyfin wire format.
		PositionTicks *int64 `json:"PositionTicks"` //nolint:tagliatelle // The Jellyfin wire format.
	}

	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil || body.PositionTicks == nil || r.Method != http.MethodPost {
		http.Error(w, "a report names the item and its position", http.StatusBadRequest)

		return
	}

	c.known(w, body.ItemID)
}

// known answers 204 for one of the numbered albums' tracks, or 404 for any other item.
//
// Parameters:
//   - w: the response.
//   - id: the item ID.
func (c fakeCatalog) known(w http.ResponseWriter, id string) {
	track, isTrack := strings.CutPrefix(id, "t")
	album, _, _ := strings.Cut(track, "-")

	number, err := strconv.Atoi(album)
	if err != nil || !isTrack || number < 0 || number >= c.albums {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	w.WriteHeader(http.StatusNoContent)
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
