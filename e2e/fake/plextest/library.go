// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// library is the server's music to browse and search: artists, their albums, and the albums'
// tracks, each track with a file. It never changes once made.
type library struct {
	// items maps a rating key to its artist, album or track.
	items map[string]*entry
	// artists lists each music library's artists by the library's key, in the order they were
	// made.
	artists map[string][]*entry
	// albums lists each music library's albums by the library's key, newest first.
	albums map[string][]*entry
	// tracks lists each music library's tracks by the library's key, in the order they were
	// made: by artist, then album, then track number.
	tracks map[string][]*entry
	// all lists every item, each artist before its albums and each album before its tracks.
	all []*entry
}

// entry is one artist, album or track of the library.
type entry struct {
	// children lists an artist's albums or an album's tracks.
	children []*entry
	// item is the item as the server lists it.
	item item
}

// item is one artist, album or track as the server lists it.
type item struct {
	// RatingKey identifies the item.
	RatingKey string `json:"ratingKey"`
	// Type is artist, album or track.
	Type string `json:"type"`
	// Title is an artist's name, or an album's or track's title.
	Title string `json:"title"`
	// ParentRatingKey identifies an album's artist or a track's album.
	ParentRatingKey string `json:"parentRatingKey,omitempty"`
	// ParentTitle is an album's artist or a track's album.
	ParentTitle string `json:"parentTitle,omitempty"`
	// GrandparentTitle is a track's album artist.
	GrandparentTitle string `json:"grandparentTitle,omitempty"`
	// GrandparentRatingKey identifies a track's album artist.
	GrandparentRatingKey string `json:"grandparentRatingKey,omitempty"`
	// Media holds a track's file.
	Media []fakeMedia `json:"Media,omitempty"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Genre lists an album's genres.
	Genre []fakeTag `json:"Genre,omitempty"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// LeafCount is an artist's or album's track count.
	LeafCount int `json:"leafCount,omitempty"`
	// Index is a track's number.
	Index int `json:"index,omitempty"`
	// ParentIndex is a track's disc number.
	ParentIndex int `json:"parentIndex,omitempty"`
	// Year is an album's year.
	Year int `json:"year,omitempty"`
	// ParentYear is a track's album's year.
	ParentYear int `json:"parentYear,omitempty"`
	// Duration is an album's or track's length in milliseconds.
	Duration int `json:"duration,omitempty"`
	// AddedAt is when the server added the item, in epoch seconds.
	AddedAt int `json:"addedAt,omitempty"`
	// ViewCount is how many times an album or a track was played. Like a real server, the fake
	// leaves it out for an item never played.
	ViewCount int `json:"viewCount,omitempty"`
	// LastViewedAt is when a track was last played, in epoch seconds. Like a real server, the fake
	// leaves it out for an item never played.
	LastViewedAt int `json:"lastViewedAt,omitempty"`
}

// fakeTag is one tag of an item, such as a genre.
type fakeTag struct {
	// Tag is the tag's name.
	Tag string `json:"tag"`
}

// listing is the wrapper around a response that lists items.
type listing struct {
	// MediaContainer holds the response.
	MediaContainer listingBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// listingBody is the body of a response that lists items. Like a real server, the fake hoists
// the album, its rating key, artist, the artist's rating key and year of an album's tracks onto
// the body instead of repeating them.
type listingBody struct {
	// ParentRatingKey is the rating key of an album's tracks' album.
	ParentRatingKey string `json:"parentRatingKey,omitempty"`
	// ParentTitle is the album of an album's tracks.
	ParentTitle string `json:"parentTitle,omitempty"`
	// GrandparentTitle is the artist of an album's tracks.
	GrandparentTitle string `json:"grandparentTitle,omitempty"`
	// GrandparentRatingKey is the rating key of the artist of an album's tracks.
	GrandparentRatingKey string `json:"grandparentRatingKey,omitempty"`
	// Metadata lists the items.
	Metadata []item `json:"Metadata"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// ParentYear is the year of an album's tracks.
	ParentYear int `json:"parentYear,omitempty"`
	// Size is the number of items listed.
	Size int `json:"size"`
	// TotalSize is the number of items across all pages of a paged listing.
	TotalSize int `json:"totalSize,omitempty"`
}

// The library's shape, and the digit in a rating key after the music library's key that tells
// an item's type.
const (
	// artistAlbums is how many albums an artist has. A music library's last artist may have
	// fewer.
	artistAlbums = 2
	// albumTracks is how many tracks an album has.
	albumTracks = 2
	// playCycle sets the play count of an album and of each of its tracks: the album's number in
	// its music library, modulo playCycle. Album 0 was never played, album 1 was played once and
	// album 2 twice, and so on. A track played at least once was last played at [LastViewed].
	playCycle = 3
	// artistDigit marks an artist's rating key.
	artistDigit = "1"
	// albumDigit marks an album's rating key.
	albumDigit = "2"
	// trackDigit marks a track's rating key.
	trackDigit = "3"
)

// newLibrary makes the library and fills each music library with its count of albums.
//
// Parameters:
//   - sizes: each music library's album count by its key.
//
// Returns:
//   - *library: the library.
func newLibrary(sizes map[string]int) *library {
	lib := &library{
		items: map[string]*entry{}, artists: map[string][]*entry{}, albums: map[string][]*entry{},
		tracks: map[string][]*entry{}, all: nil,
	}

	for _, section := range slices.Sorted(maps.Keys(sizes)) {
		lib.artists[section] = make([]*entry, 0, (sizes[section]+artistAlbums-1)/artistAlbums)
		lib.albums[section] = make([]*entry, 0, sizes[section])
		lib.tracks[section] = make([]*entry, 0, sizes[section]*albumTracks)

		for first := 0; first < sizes[section]; first += artistAlbums {
			lib.addArtist(section, first, min(first+artistAlbums, sizes[section]))
		}
	}

	return lib
}

// add records an item.
//
// Parameters:
//   - it: the item.
//
// Returns:
//   - *entry: the item's entry.
func (l *library) add(it *item) *entry {
	added := &entry{children: nil, item: *it}

	l.items[it.RatingKey] = added
	l.all = append(l.all, added)

	return added
}

// addAlbum adds an album and its tracks.
//
// Parameters:
//   - section: the music library's key.
//   - number: the album's number in the music library, 0 for the newest.
//   - artist: the album's artist.
//
// Returns:
//   - *entry: the album's entry.
func (l *library) addAlbum(section string, number int, artist *item) *entry {
	plays, viewed := number%playCycle, 0
	if plays > 0 {
		viewed = LastViewed
	}

	album := l.add(&item{
		RatingKey: section + albumDigit + strconv.Itoa(number), Type: "album", Title: label("Album", section, number),
		ParentRatingKey: artist.RatingKey, ParentTitle: artist.Title, GrandparentRatingKey: "", GrandparentTitle: "",
		Media: nil, Genre: sectionTags(section),
		LeafCount: albumTracks, Index: 0, ParentIndex: 0, Year: sectionYears[section], ParentYear: 0,
		Duration: albumTracks * trackLength, AddedAt: trackAdded - number, ViewCount: plays, LastViewedAt: 0,
	})

	l.albums[section] = append(l.albums[section], album)

	for track := range albumTracks {
		key := section + trackDigit + strconv.Itoa(number*albumTracks+track)

		album.children = append(album.children, l.add(&item{
			RatingKey: key, Type: "track", Title: label("Track", section, number, track+1),
			ParentRatingKey: album.item.RatingKey, ParentTitle: album.item.Title, GrandparentTitle: artist.Title,
			GrandparentRatingKey: artist.RatingKey,
			Media:                fileMedia(key), Genre: nil, LeafCount: 0, Index: track + 1,
			ParentIndex: 1, Year: 0, ParentYear: album.item.Year, Duration: trackLength, AddedAt: album.item.AddedAt,
			ViewCount: plays, LastViewedAt: viewed,
		}))
	}

	l.tracks[section] = append(l.tracks[section], album.children...)

	return album
}

// addArtist adds an artist with the albums numbered from first up to end, and their tracks.
//
// Parameters:
//   - section: the music library's key.
//   - first: the number of the artist's first album.
//   - end: the number after the artist's last album.
func (l *library) addArtist(section string, first, end int) {
	number := first / artistAlbums
	artist := l.add(&item{
		RatingKey: section + artistDigit + strconv.Itoa(number), Type: "artist",
		Title: label("Artist", section, number), ParentRatingKey: "", ParentTitle: "", GrandparentTitle: "",
		GrandparentRatingKey: "", Media: nil, Genre: nil, LeafCount: (end - first) * albumTracks, Index: 0,
		ParentIndex: 0, Year: 0, ParentYear: 0, Duration: 0, AddedAt: trackAdded - first, ViewCount: 0,
		LastViewedAt: 0,
	})

	l.artists[section] = append(l.artists[section], artist)

	for album := first; album < end; album++ {
		artist.children = append(artist.children, l.addAlbum(section, album, &artist.item))
	}
}

// serve answers the library's requests: searches, an item's children and thumbnail, and items
// by rating key. It answers 404 to any other path.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (l *library) serve(resp http.ResponseWriter, req *http.Request) {
	rest, isItem := strings.CutPrefix(req.URL.Path, "/library/metadata/")
	parent, isChildren := strings.CutSuffix(rest, "/children")
	pictured, isThumb := strings.CutSuffix(rest, "/thumb")

	switch {
	case req.URL.Path == "/hubs/search":
		l.serveSearch(resp, req)
	case isItem && isChildren:
		l.serveChildren(resp, req, parent)
	case isItem && isThumb:
		l.serveThumb(resp, req, pictured)
	case isItem && !strings.Contains(rest, "/"):
		l.serveItems(resp, req, rest)
	default:
		http.NotFound(resp, req)
	}
}

// serveChildren answers an item's children: an artist's albums or an album's tracks. An album's
// tracks come with their album, its rating key, artist and year hoisted onto the body. A track
// has none.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - key: the item's rating key.
func (l *library) serveChildren(resp http.ResponseWriter, req *http.Request, key string) {
	parent, ok := l.items[key]
	if !ok {
		http.NotFound(resp, req)

		return
	}

	body := listingBody{
		ParentRatingKey: "", ParentTitle: "", GrandparentTitle: "", GrandparentRatingKey: "",
		Metadata:   itemsOf(parent.children),
		ParentYear: 0, Size: len(parent.children), TotalSize: 0,
	}

	if parent.item.Type == "album" {
		body.ParentTitle, body.GrandparentTitle, body.ParentYear = parent.item.Title, parent.item.ParentTitle,
			parent.item.Year
		body.ParentRatingKey, body.GrandparentRatingKey = parent.item.RatingKey, parent.item.ParentRatingKey

		for i := range body.Metadata {
			body.Metadata[i].ParentTitle, body.Metadata[i].GrandparentTitle, body.Metadata[i].ParentYear = "", "", 0
			body.Metadata[i].ParentRatingKey, body.Metadata[i].GrandparentRatingKey = "", ""
		}
	}

	writeListing(resp, &body)
}

// serveItems answers the items whose rating keys the request lists, and leaves out the ones the
// library does not have. It answers 404 when the library has none of them. Like a real server, it
// lists the streams of each track's file, which listings leave out.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - keys: the rating keys, separated by commas.
func (l *library) serveItems(resp http.ResponseWriter, req *http.Request, keys string) {
	var found []*entry

	for key := range strings.SplitSeq(keys, ",") {
		if match, ok := l.items[key]; ok {
			found = append(found, match)
		}
	}

	if len(found) == 0 {
		http.NotFound(resp, req)

		return
	}

	items := itemsOf(found)

	for i := range items {
		items[i].Media = withLyrics(withStreams(items[i].Media, items[i].Index), items[i].RatingKey, items[i].Index)
	}

	writeListing(resp, &listingBody{
		ParentRatingKey: "", ParentTitle: "", GrandparentTitle: "", GrandparentRatingKey: "", Metadata: items,
		ParentYear: 0, Size: len(found), TotalSize: 0,
	})
}

// itemsOf returns copies of entries' items.
//
// Parameters:
//   - entries: the entries.
//
// Returns:
//   - []item: the items, which the caller may change.
func itemsOf(entries []*entry) []item {
	items := make([]item, 0, len(entries))

	for _, listed := range entries {
		items = append(items, listed.item)
	}

	return items
}

// label names an item after its type and numbers, such as Track 3-0-1.
//
// Parameters:
//   - kind: the type's name.
//   - section: the music library's key.
//   - numbers: the item's numbers.
//
// Returns:
//   - string: the name.
func label(kind, section string, numbers ...int) string {
	parts := make([]string, 0, 1+len(numbers))

	parts = append(parts, kind+" "+section)

	for _, number := range numbers {
		parts = append(parts, strconv.Itoa(number))
	}

	return strings.Join(parts, "-")
}

// writeListing writes a response that lists items.
//
// Parameters:
//   - resp: the response.
//   - body: the listing's body.
func writeListing(resp http.ResponseWriter, body *listingBody) {
	// Items of strings and numbers always encode.
	raw, _ := json.Marshal(listing{MediaContainer: *body})

	reply(resp, string(raw))
}
