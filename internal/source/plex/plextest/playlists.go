// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// fakePlaylist is one audio playlist of the server, as the playlist listing lists it.
type fakePlaylist struct {
	// RatingKey identifies the playlist.
	RatingKey string `json:"ratingKey"`
	// Type is playlist.
	Type string `json:"type"`
	// Title is the playlist's name.
	Title string `json:"title"`
	// PlaylistType is audio.
	PlaylistType string `json:"playlistType"`
	// Composite is the server path of the image the server builds from the entries' covers.
	Composite string `json:"composite"`
	// entries are the playlist's entries in playlist order, which the listing leaves out.
	entries []item
	// LeafCount is how many entries the playlist holds.
	LeafCount int `json:"leafCount"`
	// Duration is the playlist's length in milliseconds.
	Duration int `json:"duration"`
	// Smart reports a playlist the server fills from a filter. The fake's never are.
	Smart bool `json:"smart"`
}

// playlistBody is the body of a page of the playlist listing.
type playlistBody struct {
	// Metadata lists the playlists.
	Metadata []fakePlaylist `json:"Metadata"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Size is the number of playlists listed.
	Size int `json:"size"`
	// TotalSize is the number of playlists across all pages.
	TotalSize int `json:"totalSize"`
}

// The playlists' rating keys, their images, and the entry no playlist can play.
const (
	// playlistDigit starts a playlist's rating key, which goes on with its music library's key.
	playlistDigit = "9"
	// compositeVersion ends the server path of every playlist's composite.
	compositeVersion = "1700000000"
	// fileless is the number, after a music library's key and the playlist digit, of the
	// rating key of the entry without a file that ends every playlist that has entries.
	fileless = "0"
)

// Playlist returns the rating key of the audio playlist of a music library, and the server path
// of its composite image. The playlist holds the library's tracks newest last, which is the
// reverse of the order they were made. Each track has its file. After them comes an entry
// without a file, such as a track whose file went missing. The playlist of a library without tracks is empty.
//
// Parameters:
//   - section: the music library's key, 3 or 4.
//
// Returns:
//   - ratingKey: the playlist's rating key, such as 93.
//   - composite: the server path of its composite image, which serves [Thumb] of ratingKey.
//
//nolint:nonamedreturns // Same-type returns need names.
func Playlist(section string) (ratingKey, composite string) {
	ratingKey = playlistDigit + section

	return ratingKey, "/playlists/" + ratingKey + "/composite/" + compositeVersion
}

// playlists returns the server's audio playlists, one for each music library in key order, as
// [Playlist] describes them.
//
// Returns:
//   - []fakePlaylist: the playlists.
func (l *library) playlists() []fakePlaylist {
	sections := slices.Sorted(maps.Keys(l.tracks))
	lists := make([]fakePlaylist, 0, len(sections))

	for _, section := range sections {
		key, composite := Playlist(section)

		tracks := itemsOf(l.tracks[section])
		slices.Reverse(tracks)

		duration := 0

		for i := range tracks {
			duration += tracks[i].Duration
		}

		if len(tracks) > 0 {
			tracks = append(tracks, item{
				RatingKey: section + playlistDigit + fileless, Type: "track", Title: "Missing " + section,
				ParentRatingKey: "", ParentTitle: "", GrandparentTitle: "", Media: nil, Genre: nil,
				LeafCount: 0, Index: 0, ParentIndex: 0, Year: 0, ParentYear: 0, Duration: 0, AddedAt: 0,
				ViewCount: 0,
			})
		}

		lists = append(lists, fakePlaylist{
			RatingKey: key, Type: "playlist", Title: label("Playlist", section), PlaylistType: "audio",
			Composite: composite, entries: tracks, LeafCount: len(tracks), Duration: duration, Smart: false,
		})
	}

	return lists
}

// servePlaylists answers the playlist requests: a page of the audio playlists, a page of a
// playlist's entries, and a playlist's composite. It answers 400 to a listing without a page.
// It also answers 400 to a playlist listing that does not ask for audio playlists, so a client
// that would list video playlists is caught. It answers 404 to anything else.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (l *library) servePlaylists(resp http.ResponseWriter, req *http.Request) {
	lists := l.playlists()

	rest, ok := strings.CutPrefix(req.URL.Path, "/playlists/")
	if !ok {
		servePlaylistPage(resp, req, lists)

		return
	}

	key, part, _ := strings.Cut(rest, "/")
	at := slices.IndexFunc(lists, func(list fakePlaylist) bool { return list.RatingKey == key })
	_, isComposite := strings.CutPrefix(part, "composite/")

	switch {
	case at < 0:
		http.NotFound(resp, req)
	case part == "items":
		serveEntries(resp, req, lists[at].entries)
	case isComposite && acceptsImages(req.Header.Get("Accept")):
		resp.Header().Set("Content-Type", "image/png")
		reply(resp, string(Thumb(key)))
	default:
		http.NotFound(resp, req)
	}
}

// serveEntries answers one page of a playlist's entries, with their total, or 400 for a
// request without a page.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - entries: the playlist's entries, in playlist order.
func serveEntries(resp http.ResponseWriter, req *http.Request, entries []item) {
	start, size, ok := paging(req)
	if !ok {
		http.Error(resp, "bad paging", http.StatusBadRequest)

		return
	}

	page := entries[min(start, len(entries)):min(start+size, len(entries))]

	writeListing(resp, &listingBody{
		ParentRatingKey: "", ParentTitle: "", GrandparentTitle: "", Metadata: page, ParentYear: 0,
		Size: len(page), TotalSize: len(entries),
	})
}

// servePlaylistPage answers one page of the audio playlists, with their total.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - lists: every playlist.
func servePlaylistPage(resp http.ResponseWriter, req *http.Request, lists []fakePlaylist) {
	start, size, ok := paging(req)
	if !ok || req.URL.Query().Get("playlistType") != "audio" {
		http.Error(resp, "bad paging or playlist type", http.StatusBadRequest)

		return
	}

	page := lists[min(start, len(lists)):min(start+size, len(lists))]

	// Playlists of strings and numbers always encode.
	raw, _ := json.Marshal(struct {
		MediaContainer playlistBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format.
	}{MediaContainer: playlistBody{Metadata: page, Size: len(page), TotalSize: len(lists)}})

	reply(resp, string(raw))
}
