// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Fake search3 answers.
const (
	// searchPageSize is the size of each search3 result list when the client sends no count.
	searchPageSize = 20
	// matchAllQuery is the search3 query that OpenSubsonic servers answer with everything.
	matchAllQuery = `""`
)

// search answers search3 with the artists, albums and songs whose name holds the query's text,
// in any case, each paged by its count and offset, as artistCount and artistOffset page the
// artists. An empty text, and the match-all text of two double quotes, match everything, as
// Navidrome answers them.
//
// Parameters:
//   - resp: the response.
//   - query: the request's query, with the text in query.
func (s *Subsonic) search(resp http.ResponseWriter, query url.Values) {
	text := strings.ToLower(query.Get("query"))
	if text == matchAllQuery {
		text = ""
	}

	matches := func(name string) bool { return strings.Contains(strings.ToLower(name), text) }

	var (
		artists []subsonicArtist
		albums  []subsonicAlbum
		songs   []subsonicSong
	)

	for index := range s.albums {
		album := &s.albums[index]

		if matches(album.Artist) && s.artistIndex(album.Artist) == index {
			artists = append(artists, subsonicArtist{
				ID: artistPrefix + strconv.Itoa(index), Name: album.Artist, AlbumCount: s.albumCount(album.Artist),
			})
		}

		if matches(album.Title) {
			albums = append(albums, s.listed(index))
		}

		for track := range album.Tracks {
			if matches(album.Tracks[track].Title) {
				songs = append(songs, s.song(index, track))
			}
		}
	}

	writeSubsonic(resp, ok(map[string]any{"searchResult3": map[string]any{
		"artist": searchPage(artists, query, "artist"), "album": searchPage(albums, query, "album"),
		"song": searchPage(songs, query, "song"),
	}}))
}

// searchPage returns the page of a search3 result list its count and offset ask for: kind
// followed by Count and Offset, as songCount and songOffset page the songs. A missing count
// means searchPageSize, as Navidrome reads it.
//
// Parameters:
//   - found: every match.
//   - query: the request's query.
//   - kind: artist, album or song.
//
// Returns:
//   - []T: the page, empty past the end.
func searchPage[T any](found []T, query url.Values, kind string) []T {
	start := min(max(atoi(query.Get(kind+"Offset"), 0), 0), len(found))
	end := min(start+max(atoi(query.Get(kind+"Count"), searchPageSize), 0), len(found))

	return found[start:end]
}
