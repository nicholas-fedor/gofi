// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfintest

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

// The catalog's item lengths.
const (
	// catalogTick is the unit Jellyfin measures lengths in.
	catalogTick = 100 * time.Nanosecond
	// trackLength is how long each track plays.
	trackLength = time.Minute
)

// CatalogTrackAdded returns when a fake server says it added a track of a numbered album: a day
// later for each album and an hour later for each track. The last track of the last album is the
// newest. The server sends it only in reply to a request whose fields list DateCreated.
//
// Parameters:
//   - album: the album's number.
//   - track: the track's number on the album.
//
// Returns:
//   - [time.Time]: the time, in UTC.
func CatalogTrackAdded(album, track int) time.Time {
	return time.Date(2025, time.January, 1+album, track, 0, 0, 0, time.UTC)
}

// TrackItems returns an album's tracks in order, or every album's.
//
// Parameters:
//   - number: the album's number, or -1 for every album.
//
// Returns:
//   - []Item: the tracks.
//
//nolint:mnd // The year, rates and gains are the tracks' own.
func (c Catalog) TrackItems(number int) []Item {
	tracks := make([]Item, 0, tracksPerAlbum*c.Albums)

	for album := range c.Albums {
		if number >= 0 && album != number {
			continue
		}

		artist := "Artist " + strconv.Itoa(album/albumsPerArtist)

		for track := 1; track <= tracksPerAlbum; track++ {
			id := strconv.Itoa(album) + "-" + strconv.Itoa(track)

			tracks = append(tracks, Item{
				NormalizationGain: new(-7.1), AlbumNormalizationGain: new(-6.5), ID: trackIDPrefix + id,
				Name:  "Song " + id,
				Album: "Album " + strconv.Itoa(album), AlbumID: CatalogAlbumID(album), AlbumArtist: artist,
				Container: "flac", DateCreated: CatalogTrackAdded(album, track).Format(time.RFC3339), Type: "",
				Artists: []string{artist}, Genres: []string{"Trip Hop"},
				MediaStreams: []MediaStream{
					{Type: typeAudio, Codec: "flac", BitDepth: 24, SampleRate: 96000, BitRate: 2304123},
				},
				ArtistItems: nil, AlbumArtists: nil, RunTimeTicks: int64(trackLength / catalogTick),
				CumulativeRunTimeTicks: 0, ChildCount: 0, IndexNumber: track, ParentIndexNumber: 1,
				ProductionYear: 2001, AlbumCount: 0,
			})
		}
	}

	return tracks
}

// CatalogAlbumID returns the item ID of a numbered album, which each of its tracks gives as its
// album.
//
// Parameters:
//   - number: the album's number.
//
// Returns:
//   - string: the ID, such as j3.
func CatalogAlbumID(number int) string {
	return albumIDPrefix + strconv.Itoa(number)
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

// albumItems returns the user's albums, the newest first, or only those of one album artist.
//
// Parameters:
//   - artistID: the album artist's ID, or "" for every album.
//
// Returns:
//   - []Item: the albums.
//
//nolint:mnd // The year is the albums' own.
func (c Catalog) albumItems(artistID string) []Item {
	albums := make([]Item, 0, c.Albums)

	for number := range c.Albums {
		artist := NameID{
			ID:   artistIDPrefix + strconv.Itoa(number/albumsPerArtist),
			Name: "Artist " + strconv.Itoa(number/albumsPerArtist),
		}
		if artistID != "" && artist.ID != artistID {
			continue
		}

		albums = append(albums, Item{
			NormalizationGain: nil, AlbumNormalizationGain: nil, ID: CatalogAlbumID(number),
			Name: "Album " + strconv.Itoa(number), Album: "", AlbumID: "", AlbumArtist: artist.Name, Container: "",
			DateCreated: "2024-05-01T10:00:00.0000000Z", Type: "", Artists: nil, Genres: []string{"Trip Hop", "Dub"},
			MediaStreams: nil, ArtistItems: nil, AlbumArtists: []NameID{artist},
			RunTimeTicks: int64(tracksPerAlbum * trackLength / catalogTick), CumulativeRunTimeTicks: 0, ChildCount: 0,
			IndexNumber: 0, ParentIndexNumber: 0, ProductionYear: 2001, AlbumCount: 0,
		})
	}

	return albums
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
//   - resp: the response.
//   - query: the request parameters.
//
//nolint:mnd // The modulo is the albums' own play counts.
func (c Catalog) albumPage(resp http.ResponseWriter, query url.Values) {
	albums := c.albumItems(query.Get("AlbumArtistIds"))
	plays := func(item *Item) int {
		number, _ := strconv.Atoi(strings.TrimPrefix(item.ID, albumIDPrefix)) //nolint:errcheck // The fake's own IDs.

		return number % 3
	}
	byName := func(first, second Item) int { return strings.Compare(first.Name, second.Name) }

	switch query.Get("SortBy") + " " + query.Get("SortOrder") {
	case "DateCreated,SortName Descending,Ascending":
	case "SortName Ascending":
		slices.SortStableFunc(albums, byName)
	case "AlbumArtist,SortName Ascending,Ascending":
		slices.SortStableFunc(albums, func(first, second Item) int {
			return cmp.Or(strings.Compare(first.AlbumArtist, second.AlbumArtist), byName(first, second))
		})
	case "ProductionYear,SortName Ascending,Ascending":
		slices.SortStableFunc(albums, func(first, second Item) int {
			return cmp.Or(cmp.Compare(first.ProductionYear, second.ProductionYear), byName(first, second))
		})
	case "PlayCount,SortName Descending,Ascending":
		slices.SortStableFunc(albums, func(first, second Item) int {
			return cmp.Or(cmp.Compare(plays(&second), plays(&first)), byName(first, second))
		})
	case "Random Ascending":
		//nolint:gosec // A random album order needs no cryptographic randomness.
		rand.Shuffle(len(albums), func(i, j int) { albums[i], albums[j] = albums[j], albums[i] })
	default:
		http.Error(resp, "unknown sort", http.StatusBadRequest)

		return
	}

	c.Page(resp, query, query.Get("SortBy"), albums)
}

// artistItems returns the user's album artists.
//
// Returns:
//   - []Item: the artists.
func (c Catalog) artistItems() []Item {
	artists := make([]Item, 0, (c.Albums+1)/albumsPerArtist)

	for number := range (c.Albums + 1) / albumsPerArtist {
		artists = append(artists, Item{
			NormalizationGain: nil, AlbumNormalizationGain: nil, ID: artistIDPrefix + strconv.Itoa(number),
			Name: "Artist " + strconv.Itoa(number), Album: "", AlbumID: "", AlbumArtist: "", Container: "",
			DateCreated: "", Type: "", Artists: nil, Genres: nil, MediaStreams: nil, ArtistItems: nil,
			AlbumArtists: nil, RunTimeTicks: 0, CumulativeRunTimeTicks: 0, ChildCount: 0, IndexNumber: 0,
			ParentIndexNumber: 0, ProductionYear: 0, AlbumCount: 0,
		})
	}

	return artists
}
