// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"strconv"
)

// Item types and sorts of a music library's listings. Each listing accepts only the sort gofi
// asks for, so a client that asks for another is caught.
const (
	// artistType is the item type of artists in a library query.
	artistType = "8"
	// albumType is the item type of albums in a library query.
	albumType = "9"
	// trackType is the item type of tracks in a library query.
	trackType = "10"
	// byTitle is the sort the fake lists artists in.
	byTitle = "titleSort"
	// newestFirst is the sort the fake lists albums in.
	newestFirst = "addedAt:desc"
	// byAlbumArtist is the sort the fake lists tracks in, a server's Album Artist sort of tracks.
	byAlbumArtist = "artist.titleSort,album.titleSort,album.year,track.absoluteIndex,track.index,track.titleSort," +
		"track.id"
)

// serveListing answers one page of a music library's artists, albums or tracks, with the
// listing's total, or 400 for another item type. Tracks come with their files and carry their
// own album, artist and year, because a page of them spans albums.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - key: the music library's key, one the library has.
func (l *library) serveListing(resp http.ResponseWriter, req *http.Request, key string) {
	switch req.URL.Query().Get("type") {
	case artistType:
		servePage(resp, req, l.artists[key], byTitle)
	case albumType:
		servePage(resp, req, l.albums[key], newestFirst)
	case trackType:
		servePage(resp, req, l.tracks[key], byAlbumArtist)
	default:
		http.Error(resp, "unknown item type", http.StatusBadRequest)
	}
}

// paging reads a listing's page. Some servers read a page of none as no limit, which is slow on
// a large library, so the fake refuses one to keep callers from relying on it.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - start: how many items to skip.
//   - size: the most items to list.
//   - ok: whether the page is one the fake answers.
//
//nolint:nonamedreturns // Same-type returns need names.
func paging(req *http.Request) (start, size int, ok bool) {
	start, startErr := strconv.Atoi(req.URL.Query().Get("X-Plex-Container-Start"))
	size, sizeErr := strconv.Atoi(req.URL.Query().Get("X-Plex-Container-Size"))

	if startErr != nil || sizeErr != nil || start < 0 || size <= 0 {
		return 0, 0, false
	}

	return start, size, true
}

// servePage answers one page of a listing with the listing's total, or 400 for a request
// without a page or with a sort other than the listing's.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - entries: the whole listing, in its order.
//   - sort: the sort the listing is in, the only one it accepts.
func servePage(resp http.ResponseWriter, req *http.Request, entries []*entry, sort string) {
	start, size, ok := paging(req)
	if !ok || req.URL.Query().Get("sort") != sort {
		http.Error(resp, "bad paging or sort", http.StatusBadRequest)

		return
	}

	from := min(start, len(entries))
	page := entries[from : from+min(size, len(entries)-from)]

	writeListing(resp, &listingBody{
		ParentTitle: "", GrandparentTitle: "", Metadata: itemsOf(page), ParentYear: 0, Size: len(page),
		TotalSize: len(entries),
	})
}
