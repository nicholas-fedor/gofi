// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// The lyrics of the catalog's songs. The first song of each numbered album has lyrics, and the
// second has none.
const (
	// CatalogLyricsOffset is how many milliseconds earlier the synced lyrics of an OpenSubsonic
	// catalog are sung than their lines say.
	CatalogLyricsOffset = 100
	// lyricsSong is the number of the song on each album that has lyrics.
	lyricsSong = 1
)

// CatalogLyrics returns the lines of the lyrics of a song with lyrics, the same for every such
// song. An OpenSubsonic catalog sings them 0, 2 and 3.5 seconds in, moved by
// [CatalogLyricsOffset], and getLyrics sends them as plain text.
//
// Returns:
//   - []string: the lines.
func CatalogLyrics() []string {
	return []string{"Did you realize", "No one can see inside your view", "Did you realize"}
}

// extensions answers getOpenSubsonicExtensions with the songLyrics extension for an OpenSubsonic
// catalog, and with an unknown method's failure for any other.
//
// Parameters:
//   - resp: the response.
func (c Catalog) extensions(resp http.ResponseWriter, _ url.Values) {
	if !c.OpenSubsonic {
		catalogError(resp, codeGeneric, "Unknown method")

		return
	}

	type extension struct {
		Name     string `json:"name"`
		Versions []int  `json:"versions"`
	}

	WriteReply(resp, "openSubsonicExtensions", []extension{{Name: "songLyrics", Versions: []int{1}}})
}

// lyricsByID answers getLyricsBySongId for an OpenSubsonic catalog. A song with lyrics has a set
// that is not synced followed by a synced set with an offset of [CatalogLyricsOffset], and a song
// without lyrics has no set. It answers error 70 for any other song, and an unknown method's
// failure from a catalog that is not OpenSubsonic.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) lyricsByID(resp http.ResponseWriter, query url.Values) {
	if !c.OpenSubsonic {
		catalogError(resp, codeGeneric, "Unknown method")

		return
	}

	_, track, ok := c.songNumbers(query.Get("id"))
	if !ok {
		catalogError(resp, codeNotFound, "Song not found")

		return
	}

	sets := []map[string]any{}

	if track == lyricsSong {
		plain := make([]map[string]any, 0, len(CatalogLyrics()))
		synced := make([]map[string]any, 0, len(CatalogLyrics()))

		for i, words := range CatalogLyrics() {
			plain = append(plain, map[string]any{"value": words})
			synced = append(synced, map[string]any{"start": []int{0, 2000, 3500}[i], "value": words})
		}

		sets = append(sets,
			map[string]any{"lang": "und", "synced": false, "line": plain},
			map[string]any{"lang": "eng", "synced": true, "offset": CatalogLyricsOffset, "line": synced},
		)
	}

	WriteReply(resp, "lyricsList", map[string]any{"structuredLyrics": sets})
}

// plainLyrics answers getLyrics with the lyrics of the song with lyrics whose artist and title the
// request names, as plain text, and with no text for any other song.
//
// Parameters:
//   - resp: the response.
//   - query: the request parameters.
func (c Catalog) plainLyrics(resp http.ResponseWriter, query url.Values) {
	for number := range c.Albums {
		song := CatalogSongs(number)[lyricsSong-1]

		if song.Artist == query.Get("artist") && song.Title == query.Get("title") {
			text := strings.Join(CatalogLyrics(), "\n")
			WriteReply(resp, "lyrics", map[string]any{"artist": song.Artist, "title": song.Title, "value": text})

			return
		}
	}

	WriteReply(resp, "lyrics", map[string]any{})
}

// songNumbers reads the numbers in a song ID such as s3-1.
//
// Parameters:
//   - id: the ID.
//
// Returns:
//   - album: the number of the song's album.
//   - track: the song's number on the album.
//   - ok: whether the ID is that of a song of a numbered album on the server.
//
//nolint:nonamedreturns // Same-type returns need names.
func (c Catalog) songNumbers(id string) (album, track int, ok bool) {
	digits, isSong := strings.CutPrefix(id, songIDPrefix)
	albumDigits, trackDigits, _ := strings.Cut(digits, "-")
	album, known := c.number(albumIDPrefix + albumDigits)
	track, err := strconv.Atoi(trackDigits)

	return album, track, isSong && known && err == nil && track >= 1 && track <= songsPerAlbum
}
