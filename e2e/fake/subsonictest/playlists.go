// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"net/http"
	"net/url"
	"slices"
)

// subsonicPlaylist is a playlist as getPlaylists describes it.
type subsonicPlaylist struct {
	// ID identifies the playlist.
	ID string `json:"id"`
	// Name is the playlist name.
	Name string `json:"name"`
	// Owner is the user name of the playlist's owner.
	Owner string `json:"owner"`
	// SongCount is how many songs the playlist holds.
	SongCount int `json:"songCount"`
	// Duration is the playlist's length in seconds.
	Duration int `json:"duration"`
}

// subsonicPlaylistSongs is a playlist with its songs, as getPlaylist describes it.
type subsonicPlaylistSongs struct { // betteralign:ignore // The embedded playlist comes first, for lint.
	subsonicPlaylist

	// Entry lists the playlist's songs in playlist order.
	Entry []subsonicSong `json:"entry"`
}

// The fake's one playlist.
const (
	// SubsonicPlaylistTitle is the name of the fake's playlist, which holds every song of the
	// server's albums, the oldest album's first.
	SubsonicPlaylistTitle = "Late Night"
	// subsonicPlaylistID identifies the fake's playlist.
	subsonicPlaylistID = "pl-1"
)

// servePlaylists answers the playlist calls getPlaylists and getPlaylist. It answers any other
// method with an error.
//
// Parameters:
//   - resp: the response.
//   - method: the method, without .view.
//   - query: the request parameters.
func (s *Fake) servePlaylists(resp http.ResponseWriter, method string, query url.Values) {
	switch method {
	case "getPlaylists":
		s.playlists(resp)
	case "getPlaylist":
		s.playlist(resp, query.Get("id"))
	default:
		writeSubsonic(resp, failed(codeNotFound, "Unknown method "+method))
	}
}

// playlists answers getPlaylists with the fake's one playlist, owned by its user.
//
// Parameters:
//   - resp: the response.
func (s *Fake) playlists(resp http.ResponseWriter) {
	writeSubsonic(resp, ok(map[string]any{
		"playlists": map[string]any{"playlist": []subsonicPlaylist{s.listedPlaylist()}},
	}))
}

// playlist answers getPlaylist with the fake's playlist and its songs, or an error for any
// other playlist.
//
// Parameters:
//   - resp: the response.
//   - id: the playlist ID.
func (s *Fake) playlist(resp http.ResponseWriter, id string) {
	if id != subsonicPlaylistID {
		writeSubsonic(resp, failed(codeNotFound, "Playlist not found"))

		return
	}

	writeSubsonic(resp, ok(map[string]any{
		"playlist": subsonicPlaylistSongs{subsonicPlaylist: s.listedPlaylist(), Entry: s.playlistSongs()},
	}))
}

// listedPlaylist describes the fake's playlist as getPlaylists does.
//
// Returns:
//   - subsonicPlaylist: the playlist, with its song count and length.
func (s *Fake) listedPlaylist() subsonicPlaylist {
	songs := s.playlistSongs()
	length := 0

	for i := range songs {
		length += songs[i].Duration
	}

	return subsonicPlaylist{
		ID: subsonicPlaylistID, Name: SubsonicPlaylistTitle, Owner: s.User, SongCount: len(songs),
		Duration: length,
	}
}

// playlistSongs returns the songs of the fake's playlist: every song of the server's albums,
// the oldest album's first, each album's in order.
//
// Returns:
//   - []subsonicSong: the songs.
func (s *Fake) playlistSongs() []subsonicSong {
	var songs []subsonicSong

	for index, album := range slices.Backward(s.albums) {
		for track := range album.Tracks {
			songs = append(songs, s.song(index, track))
		}
	}

	return songs
}
