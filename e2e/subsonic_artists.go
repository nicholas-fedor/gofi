// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// artistGroup is one index letter of the getArtists answer.
type artistGroup struct {
	// Name is the index letter.
	Name string `json:"name"`
	// Artist lists the artists under the letter, by name.
	Artist []subsonicArtist `json:"artist"`
}

// artists answers getArtists with every album artist, by name ignoring case, grouped under the
// first letter of the name.
//
// Parameters:
//   - resp: the response.
func (s *Subsonic) artists(resp http.ResponseWriter) {
	var all []subsonicArtist

	for index := range s.albums {
		artist := s.albums[index].Artist

		if s.artistIndex(artist) == index {
			all = append(all, subsonicArtist{
				ID: artistPrefix + strconv.Itoa(index), Name: artist, AlbumCount: s.albumCount(artist),
			})
		}
	}

	slices.SortFunc(all, func(a, b subsonicArtist) int { return foldCompare(a.Name, b.Name) })

	var groups []artistGroup

	for _, artist := range all {
		letter := strings.ToUpper(artist.Name[:1])

		if len(groups) == 0 || groups[len(groups)-1].Name != letter {
			groups = append(groups, artistGroup{Name: letter, Artist: nil})
		}

		groups[len(groups)-1].Artist = append(groups[len(groups)-1].Artist, artist)
	}

	writeSubsonic(resp, ok(map[string]any{"artists": map[string]any{"index": groups}}))
}
