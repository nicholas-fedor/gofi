// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// fakeGenre is one genre of a music library's albums, with the tag ID the library keys it with.
type fakeGenre struct {
	// key is the genre's tag ID.
	key string
	// tag is the genre's name.
	tag string
}

// choiceListing is the wrapper around a response that lists the choices of a library's filter.
type choiceListing struct {
	// MediaContainer holds the response.
	MediaContainer choiceBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// choiceBody is the body of a response that lists the choices of a library's filter.
type choiceBody struct {
	// Directory lists the choices.
	Directory []choice `json:"Directory"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Size is the number of choices.
	Size int `json:"size"`
}

// choice is one choice of a library's filter.
type choice struct {
	// FastKey lists the choice's albums.
	FastKey string `json:"fastKey"`
	// Key is the choice's value, which is a genre's tag ID or a decade's first year.
	Key string `json:"key"`
	// Title names the choice, such as Trip Hop or 1990s.
	Title string `json:"title"`
	// Type is the filter by genre or decade.
	Type string `json:"type"`
}

// The filters of a music library's albums the fake lists the choices of.
const (
	// genreFilter is the albums' genre, whose values are tag IDs.
	genreFilter = "genre"
	// decadeFilter is the albums' decade, whose values are first years.
	decadeFilter = "decade"
	// decadeYears is how many years a decade spans.
	decadeYears = 10
	// firstYear is the year of every album of library 3.
	firstYear = 1998
	// secondYear is the year of every album of library 4.
	secondYear = 2004
)

var (
	// sectionGenres lists the genres that every album of each music library has, by the library's
	// key. Each library keys a genre with a tag ID of its own, such as Trip Hop's 301 in library 3
	// and 401 in library 4, and library 3 has no Downtempo.
	sectionGenres = map[string][]fakeGenre{
		"3": {{key: "301", tag: "Trip Hop"}},
		"4": {{key: "401", tag: "Trip Hop"}, {key: "402", tag: "Downtempo"}},
	}
	// sectionYears holds the year of every album of each music library, by the library's key.
	sectionYears = map[string]int{"3": firstYear, "4": secondYear}
)

// serveFilter answers the choices of one filter of a music library's albums. The choices are the
// genres of its albums, by name, or the decades they come from, newest first. It answers 400 for
// any item type but albums, and 404 for another filter.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - key: the music library's key, which the library has.
//   - filter: the filter on genre or decade.
func (l *library) serveFilter(resp http.ResponseWriter, req *http.Request, key, filter string) {
	if req.URL.Query().Get("type") != albumType {
		http.Error(resp, "filter choices of albums only", http.StatusBadRequest)

		return
	}

	// A library without albums offers no choices.
	choices := []choice{}
	empty := len(l.albums[key]) == 0

	switch {
	case filter == genreFilter && !empty:
		for _, genre := range sectionGenres[key] {
			choices = append(choices, newChoice(key, filter, genre.key, genre.tag))
		}

		slices.SortFunc(choices, func(a, b choice) int { return strings.Compare(a.Title, b.Title) })
	case filter == decadeFilter && !empty:
		decade := sectionYears[key] / decadeYears * decadeYears

		choices = append(choices, newChoice(key, filter, strconv.Itoa(decade), strconv.Itoa(decade)+"s"))
	case filter == genreFilter || filter == decadeFilter:
	default:
		http.NotFound(resp, req)

		return
	}

	// Choices of strings always encode.
	raw, _ := json.Marshal(choiceListing{MediaContainer: choiceBody{Directory: choices, Size: len(choices)}})

	reply(resp, string(raw))
}

// shelved returns the albums of a music library that a listing's genre and decade keep, or every
// album when it names neither. A genre is one of the library's tag IDs, and a decade a first year.
//
// Parameters:
//   - albums: the library's albums, in the listing's order.
//   - key: the music library's key.
//   - query: the listing's query.
//
// Returns:
//   - []*entry: the albums kept, in the same order.
//   - bool: whether the decade is a year where it is named.
func shelved(albums []*entry, key string, query url.Values) ([]*entry, bool) {
	if query.Has(decadeFilter) {
		decade, err := strconv.Atoi(query.Get(decadeFilter))
		if err != nil {
			return nil, false
		}

		albums = slices.DeleteFunc(slices.Clone(albums), func(album *entry) bool {
			return album.item.Year < decade || album.item.Year >= decade+decadeYears
		})
	}

	if query.Has(genreFilter) {
		name := ""

		for _, genre := range sectionGenres[key] {
			if genre.key == query.Get(genreFilter) {
				name = genre.tag
			}
		}

		albums = slices.DeleteFunc(slices.Clone(albums), func(album *entry) bool {
			return !slices.Contains(album.item.Genre, fakeTag{Tag: name})
		})
	}

	return albums, true
}

// sectionTags returns the genre tags that every album of a music library has.
//
// Parameters:
//   - key: the music library's key.
//
// Returns:
//   - []fakeTag: the tags, in the library's order.
func sectionTags(key string) []fakeTag {
	tags := make([]fakeTag, 0, len(sectionGenres[key]))

	for _, genre := range sectionGenres[key] {
		tags = append(tags, fakeTag{Tag: genre.tag})
	}

	return tags
}

// newChoice returns one choice of a music library's filter, with the path that lists its albums.
//
// Parameters:
//   - key: the music library's key.
//   - filter: the filter on genre or decade.
//   - value: the choice's value.
//   - title: the choice's name.
//
// Returns:
//   - choice: the choice.
func newChoice(key, filter, value, title string) choice {
	fast := "/library/sections/" + key + "/all?" + url.Values{"type": {albumType}, filter: {value}}.Encode()

	return choice{FastKey: fast, Key: value, Title: title, Type: filter}
}
