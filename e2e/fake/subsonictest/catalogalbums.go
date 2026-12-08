// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"cmp"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// catalogResult is what one search3 call found, each kind in album order.
type catalogResult struct {
	// Artist lists the artists found.
	Artist []catalogArtist `json:"artist"`
	// Album lists the albums found.
	Album []Album `json:"album"`
	// Song lists the songs found.
	Song []Song `json:"song"`
}

// The search3 parameters that set how many results of each kind a call gets.
const (
	// countArtists is the parameter of the artists.
	countArtists = "artistCount"
	// countAlbums is the parameter of the albums.
	countAlbums = "albumCount"
	// countSongs is the parameter of the songs.
	countSongs = "songCount"
)

// searchCounts lists the search3 parameters in the order a refusal checks them.
var searchCounts = []string{countArtists, countAlbums, countSongs}

// CatalogDiscography returns the albums of a fake server, the newest first. Their dates, names,
// artists, years and play counts each give a different order. Massive Attack (ar1) has three
// albums, which getArtist returns by ID. Demo has no artist and no year. Navidrome would leave
// "homogenic" and "Blue Lines" out of the most played list, since they were never played.
//
// Returns:
//   - []Album: the albums.
//
//nolint:mnd // The years and play counts are the albums' own.
func CatalogDiscography() []Album {
	album := func(id, name, artist, artistID, created string, year, plays int) Album {
		return Album{
			ID: id, Name: name, Artist: artist, ArtistID: artistID, Genre: "Trip Hop",
			Created: "2024-05-0" + created + "T10:00:00Z", Year: year, SongCount: songsPerAlbum, Duration: 120,
			PlayCount: plays,
		}
	}

	return []Album{
		album("al6", "Demo", "", "", "6", 0, 1),
		album("al3", "Heligoland", "Massive Attack", "ar1", "5", 2010, 3),
		album("al4", "Dummy", "Portishead", "ar2", "4", 1994, 12),
		album("al1", "Mezzanine", "Massive Attack", "ar1", "3", 1998, 9),
		album("al5", "homogenic", "Björk", "ar3", "2", 1997, 0),
		album("al2", "Blue Lines", "Massive Attack", "ar1", "1", 1991, 0),
	}
}

// CatalogAlbumID returns the ID of a numbered album, which each of its songs gives as its
// album.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - string: the ID, such as al3.
func CatalogAlbumID(number int) string {
	return albumIDPrefix + strconv.Itoa(number)
}

// CatalogSongs returns the songs of a numbered album, in track order.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - []Song: the songs.
//
//nolint:mnd // The lengths, rates and gains are the songs' own.
func CatalogSongs(number int) []Song {
	songs := make([]Song, 0, songsPerAlbum)

	for track := 1; track <= songsPerAlbum; track++ {
		id := strconv.Itoa(number) + "-" + strconv.Itoa(track)

		songs = append(songs, Song{
			ReplayGain: ReplayGain{
				TrackGain: new(-7.1), AlbumGain: new(-6.5), TrackPeak: new(0.98), AlbumPeak: new(1.0),
			},
			ID: songIDPrefix + id, Title: "Song " + id, Album: "Album " + strconv.Itoa(number),
			AlbumID: CatalogAlbumID(number), Artist: "Artist " + strconv.Itoa(number/albumsPerArtist),
			DisplayAlbumArtist: "", Genre: "Trip Hop", Suffix: "flac", ContentType: "",
			Created: CatalogSongAdded(number, track).Format(time.RFC3339), Size: 0, Duration: 60,
			Track: track, DiscNumber: 1, Year: 2000, BitDepth: 16, SamplingRate: 44100, BitRate: 1011,
		})
	}

	return songs
}

// CatalogSongAdded returns when a fake server says it added a song of a numbered album. Each album
// came a day after the one before it, and each track an hour after the one before it. The last
// song of the last album is the newest.
//
// Parameters:
//   - number: the album's number.
//   - track: the song's track number.
//
// Returns:
//   - [time.Time]: the time, in UTC.
func CatalogSongAdded(number, track int) time.Time {
	return time.Date(2025, time.January, 1+number, track, 0, 0, 0, time.UTC)
}

// CatalogCover returns the bytes a fake server sends as an album's cover. They are the start of a
// PNG file followed by the album's ID, which makes each album's cover differ. The servers never
// decode it.
//
// Parameters:
//   - id: the album's ID.
//
// Returns:
//   - []byte: the cover.
func CatalogCover(id string) []byte {
	return []byte("\x89PNG\r\n\x1a\n" + id)
}

// albumList answers getAlbumList2 with one page of a list in the list's order, as Navidrome
// does. The lists are:
//   - the newest albums.
//   - by name or by artist, ignoring case.
//   - by year within fromYear and toYear.
//   - the albums played at least once, by play count.
//   - a new random order on every call.
//
// Like real servers, it sends at most 500 albums whatever the size. It refuses a list it does
// not know or a byYear list without both years.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) albumList(resp http.ResponseWriter, query url.Values) {
	offset, offsetErr := strconv.Atoi(query.Get("offset"))
	size, sizeErr := strconv.Atoi(query.Get("size"))
	albums, known := c.sortedList(query)

	if !known || offsetErr != nil || sizeErr != nil || offset < 0 || size < 1 {
		catalogError(resp, codeBadParameter, "bad list")

		return
	}

	if c.Total {
		resp.Header().Set("X-Total-Count", strconv.Itoa(len(albums)))
	}

	from := min(offset, len(albums))
	page := albums[from : from+min(size, catalogPage, len(albums)-from)]

	WriteReply(resp, "albumList2", map[string]any{fieldAlbum: page})
}

// all returns every album on the server, the newest first.
//
// Returns:
//   - []Album: the albums, in a new slice.
func (c Catalog) all() []Album {
	if c.List != nil {
		return slices.Clone(c.List)
	}

	albums := make([]Album, 0, c.Albums)

	for number := range c.Albums {
		albums = append(albums, catalogAlbum(number))
	}

	return albums
}

// artist answers getArtist with every album of the artist by album ID, an order of the
// server's own.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) artist(resp http.ResponseWriter, query url.Values) {
	id := query.Get("id")
	albums := slices.DeleteFunc(c.all(), func(album Album) bool { return id == "" || album.ArtistID != id })

	if len(albums) == 0 {
		catalogError(resp, codeNotFound, "Artist not found")

		return
	}

	slices.SortFunc(albums, func(a, b Album) int { return strings.Compare(a.ID, b.ID) })

	WriteReply(resp, "artist", map[string]any{"id": id, "name": albums[0].Artist, fieldAlbum: albums})
}

// song answers getSong with a numbered album's song and its play count, which is the album's
// number. An OpenSubsonic catalog also sends when the song was last played: [CatalogPlayed] for a
// song played at least once, or "" for one never played. It answers error 70 for any other song.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) song(resp http.ResponseWriter, query url.Values) {
	number, index, ok := c.songNumbers(query.Get("id"))
	if !ok {
		catalogError(resp, codeNotFound, "Song not found")

		return
	}

	song := struct {
		Song

		Played    *string `json:"played,omitempty"`
		PlayCount int     `json:"playCount"`
	}{Song: CatalogSongs(number)[index-1], Played: nil, PlayCount: number}

	if c.OpenSubsonic {
		played := ""
		if number > 0 {
			played = CatalogPlayed
		}

		song.Played = &played
	}

	WriteReply(resp, "song", song)
}

// sortedList returns the whole list a getAlbumList2 call asks for, in its order.
//
// Parameters:
//   - query: the request parameters.
//
// Returns:
//   - []Album: the list.
//   - bool: whether the server knows the list.
func (c Catalog) sortedList(query url.Values) ([]Album, bool) {
	albums := c.all()
	byName := func(a, b Album) int { return serverNames(a.Name, b.Name) }

	switch query.Get("type") {
	case "newest":
	case "alphabeticalByName":
		slices.SortStableFunc(albums, byName)
	case "alphabeticalByArtist":
		slices.SortStableFunc(albums, func(a, b Album) int {
			return cmp.Or(serverNames(a.Artist, b.Artist), byName(a, b))
		})
	case "byYear":
		return yearList(albums, query)
	case "frequent":
		albums = slices.DeleteFunc(albums, func(album Album) bool { return album.PlayCount == 0 })
		slices.SortStableFunc(albums, func(a, b Album) int { return cmp.Compare(b.PlayCount, a.PlayCount) })
	case "random":
		//nolint:gosec // A random album order needs no cryptographic randomness.
		rand.Shuffle(len(albums), func(i, j int) { albums[i], albums[j] = albums[j], albums[i] })
	default:
		return nil, false
	}

	return albums, true
}

// catalogAlbum returns one numbered album.
//
// Parameters:
//   - number: the album's number, 0 for the newest.
//
// Returns:
//   - Album: the album.
//
//nolint:mnd // The year and the length are the album's own.
func catalogAlbum(number int) Album {
	artist := strconv.Itoa(number / albumsPerArtist)

	return Album{
		ID: CatalogAlbumID(number), Name: "Album " + strconv.Itoa(number), Artist: "Artist " + artist,
		ArtistID: artistIDPrefix + artist, Genre: "Trip Hop", Created: "2024-05-01T10:00:00Z", Year: 2000,
		SongCount: songsPerAlbum, Duration: 120, PlayCount: number % 3,
	}
}

// yearList returns the albums released from the fromYear to the toYear of a byYear list, by name
// within a year. They come oldest first, or newest first when fromYear is the later.
//
// Parameters:
//   - albums: every album.
//   - query: the request parameters.
//
// Returns:
//   - []Album: the list.
//   - bool: whether the request gives both years.
func yearList(albums []Album, query url.Values) ([]Album, bool) {
	from, fromErr := strconv.Atoi(query.Get("fromYear"))
	to, toErr := strconv.Atoi(query.Get("toYear"))

	if fromErr != nil || toErr != nil {
		return nil, false
	}

	albums = slices.DeleteFunc(albums, func(album Album) bool {
		return album.Year < min(from, to) || album.Year > max(from, to)
	})

	slices.SortStableFunc(albums, func(left, right Album) int {
		byYear := cmp.Compare(left.Year, right.Year)
		if from > to {
			byYear = -byYear
		}

		return cmp.Or(byYear, serverNames(left.Name, right.Name))
	})

	return albums, true
}

// serverNames compares two names as the fake server sorts them: ignoring case, then exactly.
//
// Parameters:
//   - first: a name.
//   - second: another name.
//
// Returns:
//   - int: negative when first comes first.
func serverNames(first, second string) int {
	return cmp.Or(strings.Compare(strings.ToLower(first), strings.ToLower(second)), strings.Compare(first, second))
}
