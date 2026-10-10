// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// subsonicAlbumSongs is an album with its songs, as getAlbum describes it.
type subsonicAlbumSongs struct {
	subsonicAlbum

	// Song lists the album's songs in order.
	Song []subsonicSong `json:"song"`
}

// Fake page size and IDs.
const (
	// defaultPage is the getAlbumList2 page size when the client sends none.
	defaultPage = 10
	// albumPrefix starts an album ID.
	albumPrefix = "al-"
	// artistPrefix starts an artist ID.
	artistPrefix = "ar-"
	// songPrefix starts a song ID.
	songPrefix = "so-"
)

// album answers getAlbum.
//
// Parameters:
//   - resp: the response.
//   - id: the album ID.
func (s *Subsonic) album(resp http.ResponseWriter, id string) {
	index, found := s.index(albumPrefix, id)
	if !found {
		writeSubsonic(resp, failed(codeNotFound, "Album not found"))

		return
	}

	album := &s.albums[index]
	songs := make([]subsonicSong, 0, len(album.Tracks))

	for track := range album.Tracks {
		songs = append(songs, s.song(index, track))
	}

	writeSubsonic(resp, ok(map[string]any{"album": subsonicAlbumSongs{subsonicAlbum: s.listed(index), Song: songs}}))
}

// albumList answers getAlbumList2 with one page of albums, newest first, and the total in the
// header Navidrome sends it in.
//
// Parameters:
//   - resp: the response.
//   - offset: how many albums to skip.
//   - size: the page size.
func (s *Subsonic) albumList(resp http.ResponseWriter, offset, size string) {
	start := min(max(atoi(offset, 0), 0), len(s.albums))
	end := min(start+max(atoi(size, defaultPage), 0), len(s.albums))

	page := make([]subsonicAlbum, 0, end-start)
	for index := start; index < end; index++ {
		page = append(page, s.listed(index))
	}

	resp.Header().Set("X-Total-Count", strconv.Itoa(len(s.albums)))
	writeSubsonic(resp, ok(map[string]any{"albumList2": map[string]any{"album": page}}))
}

// artist answers getArtist with every album of an artist.
//
// Parameters:
//   - resp: the response.
//   - id: the artist ID.
func (s *Subsonic) artist(resp http.ResponseWriter, id string) {
	first, found := s.index(artistPrefix, id)
	if !found {
		writeSubsonic(resp, failed(codeNotFound, "Artist not found"))

		return
	}

	var albums []subsonicAlbum

	for index := range s.albums {
		if s.albums[index].Artist == s.albums[first].Artist {
			albums = append(albums, s.listed(index))
		}
	}

	writeSubsonic(resp, ok(map[string]any{"artist": map[string]any{
		"id": id, "name": s.albums[first].Artist, "album": albums,
	}}))
}

// search answers search3 with the artists, albums and songs whose name holds query, in any
// case.
//
// Parameters:
//   - resp: the response.
//   - query: the text to look for.
func (s *Subsonic) search(resp http.ResponseWriter, query string) {
	matches := func(text string) bool { return strings.Contains(strings.ToLower(text), strings.ToLower(query)) }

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
		"artist": artists, "album": albums, "song": songs,
	}}))
}

// stream answers stream with the song's audio.
//
// Parameters:
//   - resp: the response.
//   - id: the song ID.
func (s *Subsonic) stream(resp http.ResponseWriter, id string) {
	index, track, found := s.songIndex(id)
	if !found {
		writeSubsonic(resp, failed(codeNotFound, "Song not found"))

		return
	}

	resp.Header().Set("Content-Type", wavType)

	_, _ = resp.Write(wavFile(&s.albums[index], track)) //nolint:errcheck // A client that hung up needs no song.
}

// songIndex reads the album and track indexes from a song ID.
//
// Parameters:
//   - id: the song ID.
//
// Returns:
//   - index: the album index.
//   - track: the track's index in the album.
//   - found: whether the ID names a song the server holds.
//
//nolint:nonamedreturns // Same-type returns need names.
func (s *Subsonic) songIndex(id string) (index, track int, found bool) {
	text, found := strings.CutPrefix(id, songPrefix)
	albumText, trackText, _ := strings.Cut(text, "-")

	index, albumErr := strconv.Atoi(albumText)
	track, trackErr := strconv.Atoi(trackText)

	if !found || albumErr != nil || trackErr != nil || index < 0 || index >= len(s.albums) {
		return 0, 0, false
	}

	return index, track, track >= 0 && track < len(s.albums[index].Tracks)
}

// albumCount counts the albums of an artist.
//
// Parameters:
//   - artist: the artist name.
//
// Returns:
//   - int: the album count.
func (s *Subsonic) albumCount(artist string) int {
	count := 0

	for index := range s.albums {
		if s.albums[index].Artist == artist {
			count++
		}
	}

	return count
}

// artistIndex returns the index of an artist's first album, which names the artist's ID.
//
// Parameters:
//   - artist: the artist name.
//
// Returns:
//   - int: the index, or -1 for an unknown artist.
func (s *Subsonic) artistIndex(artist string) int {
	for index := range s.albums {
		if s.albums[index].Artist == artist {
			return index
		}
	}

	return -1
}

// index reads the album index from an album or artist ID.
//
// Parameters:
//   - prefix: the ID's prefix.
//   - id: the ID.
//
// Returns:
//   - int: the album index.
//   - bool: whether the ID names an album the server holds.
func (s *Subsonic) index(prefix, id string) (int, bool) {
	text, found := strings.CutPrefix(id, prefix)
	if !found {
		return 0, false
	}

	index, err := strconv.Atoi(text)
	if err != nil || index < 0 || index >= len(s.albums) {
		return 0, false
	}

	return index, true
}

// listed describes an album as the browse and search calls do.
//
// Parameters:
//   - index: the album index.
//
// Returns:
//   - subsonicAlbum: the album.
func (s *Subsonic) listed(index int) subsonicAlbum {
	album := &s.albums[index]

	var length time.Duration

	for _, track := range album.Tracks {
		length += track.Length
	}

	return subsonicAlbum{
		ID: albumPrefix + strconv.Itoa(index), Name: album.Title, Artist: album.Artist,
		ArtistID: artistPrefix + strconv.Itoa(s.artistIndex(album.Artist)), Year: album.Year,
		SongCount: len(album.Tracks), Duration: int(length / time.Second),
	}
}

// song describes one track of an album.
//
// Parameters:
//   - index: the album index.
//   - track: the track's index in the album.
//
// Returns:
//   - subsonicSong: the song.
func (s *Subsonic) song(index, track int) subsonicSong {
	album := &s.albums[index]

	return subsonicSong{
		ID: fmt.Sprintf("%s%d-%d", songPrefix, index, track), Title: album.Tracks[track].Title,
		Album: album.Title, Artist: album.Artist, Suffix: "wav", ContentType: wavType,
		Duration: int(album.Tracks[track].Length / time.Second), Track: track + 1, Year: album.Year,
	}
}
