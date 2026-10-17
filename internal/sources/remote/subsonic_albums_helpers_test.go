// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"cmp"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// subsonicDiscography returns the albums of a fake server whose dates, names, artists, years
// and play counts each give a different order, the newest first. Massive Attack, ar1, has three
// albums, which getArtist returns by ID. Demo has no artist and no year, and Navidrome would
// leave homogenic and Blue Lines, never played, out of the most played list.
//
// Returns:
//   - []subsonic.Album: the albums.
func subsonicDiscography() []subsonic.Album {
	album := func(id, name, artist, artistID, created string, year, plays int) subsonic.Album {
		return subsonic.Album{
			ID: id, Name: name, Artist: artist, ArtistID: artistID, Genre: "Trip Hop",
			Created: "2024-05-0" + created + "T10:00:00Z", Year: year, SongCount: 2, Duration: 120, PlayCount: plays,
		}
	}

	return []subsonic.Album{
		album("al6", "Demo", "", "", "6", 0, 1),
		album("al3", "Heligoland", "Massive Attack", "ar1", "5", 2010, 3),
		album("al4", "Dummy", "Portishead", "ar2", "4", 1994, 12),
		album("al1", "Mezzanine", "Massive Attack", "ar1", "3", 1998, 9),
		album("al5", "homogenic", "Björk", "ar3", "2", 1997, 0),
		album("al2", "Blue Lines", "Massive Attack", "ar1", "1", 1991, 0),
	}
}

// albumList answers getAlbumList2 with one page of a list, in the list's order, as Navidrome
// does: the newest albums, by name or by artist ignoring case, by year within fromYear and
// toYear, the albums played at least once by play count, or a new random order on every call.
// Like real servers, it sends at most 500 albums whatever the size, and refuses a list it does
// not know or a byYear list without both years.
//
// Parameters:
//   - w: the response.
//   - query: the request parameters.
func (c subsonicCatalog) albumList(w http.ResponseWriter, query url.Values) {
	offset, offsetErr := strconv.Atoi(query.Get("offset"))
	size, sizeErr := strconv.Atoi(query.Get("size"))
	albums, known := c.sortedList(query)

	if !known || offsetErr != nil || sizeErr != nil || offset < 0 || size < 1 {
		subsonicReply(w, "error", map[string]any{"code": 10, "message": "bad list"})

		return
	}

	if c.total {
		w.Header().Set("X-Total-Count", strconv.Itoa(len(albums)))
	}

	subsonicReply(w, "albumList2", map[string]any{"album": listing.Window(albums, offset, min(size, subsonicPage))})
}

// all returns every album the server holds, the newest first.
//
// Returns:
//   - []subsonic.Album: the albums, in a new slice.
func (c subsonicCatalog) all() []subsonic.Album {
	if c.list != nil {
		return slices.Clone(c.list)
	}

	albums := make([]subsonic.Album, 0, c.albums)

	for number := range c.albums {
		albums = append(albums, subsonicAlbum(number))
	}

	return albums
}

// artist answers getArtist with every album of the artist, by album ID, an order of the
// server's own.
//
// Parameters:
//   - w: the response.
//   - id: the artist ID.
func (c subsonicCatalog) artist(w http.ResponseWriter, id string) {
	albums := slices.DeleteFunc(c.all(), func(album subsonic.Album) bool { return id == "" || album.ArtistID != id })

	if len(albums) == 0 {
		subsonicReply(w, "error", map[string]any{"code": 70, "message": "Artist not found"})

		return
	}

	slices.SortFunc(albums, func(a, b subsonic.Album) int { return strings.Compare(a.ID, b.ID) })

	subsonicReply(w, "artist", map[string]any{"id": id, "name": albums[0].Artist, "album": albums})
}

// sortedList returns the whole list a getAlbumList2 call asks for, in its order.
//
// Parameters:
//   - query: the request parameters.
//
// Returns:
//   - []subsonic.Album: the list.
//   - bool: whether the server knows the list.
func (c subsonicCatalog) sortedList(query url.Values) ([]subsonic.Album, bool) {
	albums := c.all()
	byName := func(a, b subsonic.Album) int { return serverNames(a.Name, b.Name) }

	switch query.Get("type") {
	case subsonic.ListNewest:
	case subsonic.ListByName:
		slices.SortStableFunc(albums, byName)
	case subsonic.ListByArtist:
		slices.SortStableFunc(albums, func(a, b subsonic.Album) int {
			return cmp.Or(serverNames(a.Artist, b.Artist), byName(a, b))
		})
	case subsonic.ListByYear:
		return yearList(albums, query)
	case subsonic.ListFrequent:
		albums = slices.DeleteFunc(albums, func(album subsonic.Album) bool { return album.PlayCount == 0 })
		slices.SortStableFunc(albums, func(a, b subsonic.Album) int { return cmp.Compare(b.PlayCount, a.PlayCount) })
	case subsonic.ListRandom:
		rand.Shuffle(len(albums), func(i, j int) { albums[i], albums[j] = albums[j], albums[i] })
	default:
		return nil, false
	}

	return albums, true
}

// yearList returns the albums released from the fromYear to the toYear of a byYear list, oldest
// first, or newest first when fromYear is the later, and by name within a year.
//
// Parameters:
//   - albums: every album.
//   - query: the request parameters.
//
// Returns:
//   - []subsonic.Album: the list.
//   - bool: whether the request names both years.
func yearList(albums []subsonic.Album, query url.Values) ([]subsonic.Album, bool) {
	from, fromErr := strconv.Atoi(query.Get("fromYear"))
	to, toErr := strconv.Atoi(query.Get("toYear"))

	if fromErr != nil || toErr != nil {
		return nil, false
	}

	albums = slices.DeleteFunc(albums, func(album subsonic.Album) bool {
		return album.Year < min(from, to) || album.Year > max(from, to)
	})

	slices.SortStableFunc(albums, func(a, b subsonic.Album) int {
		byYear := cmp.Compare(a.Year, b.Year)
		if from > to {
			byYear = -byYear
		}

		return cmp.Or(byYear, serverNames(a.Name, b.Name))
	})

	return albums, true
}

// serverNames compares two names as the fake server sorts them: ignoring case, then exactly.
//
// Parameters:
//   - a: a name.
//   - b: another name.
//
// Returns:
//   - int: negative when a comes first.
func serverNames(a, b string) int {
	return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
}
