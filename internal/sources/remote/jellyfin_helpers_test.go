// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"cmp"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// jellyfinCatalog is what a fake Jellyfin server holds for its one user: albums numbered from
// 0, the newest first, two to an album artist and two tracks to an album.
type jellyfinCatalog struct {
	// albums is how many albums the user has.
	albums int
}

// The fake Jellyfin server's user, and the source key of the server the tests connect to.
const (
	// jellyfinUser is the user's ID.
	jellyfinUser = "user-1"
	// jellyfinToken is the access token the server accepts.
	jellyfinToken = "tok-1"
	// jellyfinKey is the source key of the connected server.
	jellyfinKey = "jellyfin:7"
)

var (
	// jellyfinAdded is when the fake server added every album.
	jellyfinAdded = time.Date(2024, time.May, 1, 10, 0, 0, 0, time.UTC)
	// jellyfinFormat is the format of every track on the fake server, as its streams give it: a
	// 24-bit FLAC at 96 kHz and 2,304 kbps.
	jellyfinFormat = playback.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000, Bitrate: 2304}
	// jellyfinGain is the gain data of every track on the fake server: its own normalization
	// gain and its album's, without peaks, which the server does not send.
	jellyfinGain = playback.Gain{TrackGain: -7.1, AlbumGain: -6.5, TrackGainKnown: true, AlbumGainKnown: true}
)

// jellyfinBrowser starts a fake server holding catalog and connects to it with token, through
// a client that counts requests.
//
// Parameters:
//   - t: the test.
//   - catalog: what the server holds.
//   - token: the access token to connect with.
//
// Returns:
//   - *jellyfinServer: the connected server, keyed [jellyfinKey].
//   - *counter: the requests sent.
func jellyfinBrowser(t *testing.T, catalog jellyfinCatalog, token string) (*jellyfinServer, *counter) {
	t.Helper()

	fake := httptest.NewServer(http.HandlerFunc(catalog.serve))
	t.Cleanup(fake.Close)

	client, count := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: fake.URL, ID: 7,
		Extra: map[string]string{ExtraJellyfinUser: jellyfinUser, ExtraJellyfinDevice: "device-1"},
	}

	server, err := newJellyfinServer(&acct, map[string]secrets.Secret{FieldJellyfinToken: secrets.New(token)}, client)
	require.NoError(t, err)

	return server, count
}

// jellyfinFixture opens a database and adds one Jellyfin source for the server at url, signed
// in as [jellyfinUser] with token, as gofi source add jellyfin would.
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
		Extra: map[string]string{ExtraJellyfinUser: jellyfinUser, ExtraJellyfinDevice: "device-1"},
	}

	added, err := accounts.Add(t.Context(), db, creds, &acct, map[string]secrets.Secret{
		FieldJellyfinToken: secrets.New(token),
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
func (c jellyfinCatalog) serve(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	switch {
	case !strings.Contains(r.Header.Get("Authorization"), `Token="`+jellyfinToken+`"`):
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
	case query.Get("userId") != jellyfinUser:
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
// request's SortBy and SortOrder name: added, which is the order of the albums' numbers, by
// name, by album artist and name, by year and name, by play count, most first, and name, or a
// new random order on every call. Names compare as bytes, so Album 10 sorts before Album 2. An
// album's play count is its number modulo 3. It answers 400 for any other order.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c jellyfinCatalog) albumPage(w http.ResponseWriter, query url.Values) {
	albums := c.albumItems(query.Get("AlbumArtistIds"))
	plays := func(item *jellyfin.Item) int {
		number, _ := strconv.Atoi(strings.TrimPrefix(item.ID, "j"))

		return number % 3
	}
	byName := func(a, b jellyfin.Item) int { return strings.Compare(a.Name, b.Name) }

	switch query.Get("SortBy") + " " + query.Get("SortOrder") {
	case "DateCreated,SortName Descending,Ascending":
	case "SortName Ascending":
		slices.SortStableFunc(albums, byName)
	case "AlbumArtist,SortName Ascending,Ascending":
		slices.SortStableFunc(albums, func(a, b jellyfin.Item) int {
			return cmp.Or(strings.Compare(a.AlbumArtist, b.AlbumArtist), byName(a, b))
		})
	case "ProductionYear,SortName Ascending,Ascending":
		slices.SortStableFunc(albums, func(a, b jellyfin.Item) int {
			return cmp.Or(cmp.Compare(a.ProductionYear, b.ProductionYear), byName(a, b))
		})
	case "PlayCount,SortName Descending,Ascending":
		slices.SortStableFunc(albums, func(a, b jellyfin.Item) int { return cmp.Or(cmp.Compare(plays(&b), plays(&a)), byName(a, b)) })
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
//   - []jellyfin.Item: the albums.
func (c jellyfinCatalog) albumItems(artistID string) []jellyfin.Item {
	albums := make([]jellyfin.Item, 0, c.albums)

	for number := range c.albums {
		artist := jellyfin.NameID{ID: "r" + strconv.Itoa(number/2), Name: "Artist " + strconv.Itoa(number/2)}
		if artistID != "" && artist.ID != artistID {
			continue
		}

		albums = append(albums, jellyfin.Item{
			ID: jellyfinAlbumID(number), Name: "Album " + strconv.Itoa(number), AlbumArtist: artist.Name,
			AlbumArtists: []jellyfin.NameID{artist}, ProductionYear: 2001, Genres: []string{"Trip Hop", "Dub"},
			DateCreated: "2024-05-01T10:00:00.0000000Z", RunTimeTicks: int64(2 * time.Minute / 100),
		})
	}

	return albums
}

// artistItems returns the user's album artists.
//
// Returns:
//   - []jellyfin.Item: the artists.
func (c jellyfinCatalog) artistItems() []jellyfin.Item {
	artists := make([]jellyfin.Item, 0, (c.albums+1)/2)

	for number := range (c.albums + 1) / 2 {
		artists = append(artists, jellyfin.Item{ID: "r" + strconv.Itoa(number), Name: "Artist " + strconv.Itoa(number)})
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
//   - []jellyfin.Item: the matches.
func (c jellyfinCatalog) matches(query url.Values, items []jellyfin.Item) []jellyfin.Item {
	term := strings.ToLower(query.Get("searchTerm"))
	limit, _ := strconv.Atoi(query.Get("Limit"))

	found := make([]jellyfin.Item, 0, len(items))

	for i := range items {
		if len(found) < limit && strings.Contains(strings.ToLower(items[i].Name), term) {
			found = append(found, items[i])
		}
	}

	return found
}

// page answers one page of a listing, with the listing's total, or 400 for a request without a
// page that counts its total or with a sort other than the listing's.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
//   - sortBy: the sort the listing is in, the only one it accepts.
//   - items: the whole listing, in its order.
func (c jellyfinCatalog) page(w http.ResponseWriter, query url.Values, sortBy string, items []jellyfin.Item) {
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
func (c jellyfinCatalog) reply(w http.ResponseWriter, query url.Values, items []jellyfin.Item, total int) {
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

// jellyfinAlbumID returns the item ID of the album with the given number, which its tracks name
// as their album.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - string: the ID, such as j3.
func jellyfinAlbumID(number int) string {
	return "j" + strconv.Itoa(number)
}

// trackItems returns an album's tracks in order, or every album's.
//
// Parameters:
//   - number: the album's number, or -1 for every album.
//
// Returns:
//   - []jellyfin.Item: the tracks.
func (c jellyfinCatalog) trackItems(number int) []jellyfin.Item {
	tracks := make([]jellyfin.Item, 0, 2*c.albums)

	for album := range c.albums {
		if number >= 0 && album != number {
			continue
		}

		for track := 1; track <= 2; track++ {
			id := strconv.Itoa(album) + "-" + strconv.Itoa(track)

			tracks = append(tracks, jellyfin.Item{
				ID: "t" + id, Name: "Song " + id, Album: "Album " + strconv.Itoa(album), AlbumID: jellyfinAlbumID(album),
				AlbumArtist: "Artist " + strconv.Itoa(album/2), Artists: []string{"Artist " + strconv.Itoa(album/2)},
				Container: "flac", RunTimeTicks: int64(time.Minute / 100), IndexNumber: track, ParentIndexNumber: 1,
				ProductionYear: 2001, Genres: []string{"Trip Hop"}, MediaStreams: []jellyfin.MediaStream{
					{Type: "Audio", Codec: "flac", BitDepth: 24, SampleRate: 96000, BitRate: 2304123},
				},
				NormalizationGain: new(-7.1), AlbumNormalizationGain: new(-6.5),
			})
		}
	}

	return tracks
}
