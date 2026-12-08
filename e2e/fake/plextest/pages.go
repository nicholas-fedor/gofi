// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"cmp"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Item types and sorts of a music library's listings. Each listing accepts only the sorts that
// gofi requests, which catches a client that requests another.
const (
	// artistType is the item type of artists in a library query.
	artistType = "8"
	// albumType is the item type of albums in a library query.
	albumType = "9"
	// trackType is the item type of tracks in a library query.
	trackType = "10"
	// byTitle is the sort that lists artists or albums by title.
	byTitle = "titleSort"
	// newestFirst is the sort that lists albums newest first, the order they were made in.
	newestFirst = "addedAt:desc"
	// byArtistAlbums is the sort that lists albums by artist and then by title, a server's
	// Album Artist sort of albums.
	byArtistAlbums = "artist.titleSort,album.titleSort,album.index,album.id,album.originallyAvailableAt"
	// oldestFirst is the sort that lists albums by year, oldest first, and then by title.
	oldestFirst = "year,titleSort"
	// mostPlayed is the sort that lists albums by play count, most first.
	mostPlayed = "viewCount:desc"
	// shuffled is the sort that lists albums in a random order, a new one on every request.
	shuffled = "random"
	// byAlbumArtist is the sort the fake lists tracks in by default, a server's Album Artist sort of
	// tracks, in which the fake makes them.
	byAlbumArtist = "artist.titleSort,album.titleSort,album.year,track.absoluteIndex,track.index,track.titleSort," +
		"track.id"
)

// trackSorts holds how each track sort but the default compares two tracks, the larger first for a
// sort that runs :desc. Titles compare as their bytes do, and ties keep the order the tracks were
// made in.
var trackSorts = map[string]func(a, b *entry) int{
	"artist.titleSort:desc,album.titleSort,album.year,track.absoluteIndex,track.index,track.titleSort,track.id": func(
		a, b *entry,
	) int {
		return strings.Compare(b.item.GrandparentTitle, a.item.GrandparentTitle)
	},
	"track.titleSort,track.id":      func(a, b *entry) int { return strings.Compare(a.item.Title, b.item.Title) },
	"track.titleSort:desc,track.id": func(a, b *entry) int { return strings.Compare(b.item.Title, a.item.Title) },
	"album.titleSort,track.absoluteIndex,track.index,track.id": func(a, b *entry) int {
		return strings.Compare(a.item.ParentTitle, b.item.ParentTitle)
	},
	"album.titleSort:desc,track.absoluteIndex,track.index,track.id": func(a, b *entry) int {
		return strings.Compare(b.item.ParentTitle, a.item.ParentTitle)
	},
	"track.addedAt:desc,track.id":  func(a, b *entry) int { return cmp.Compare(b.item.AddedAt, a.item.AddedAt) },
	"track.addedAt,track.id":       func(a, b *entry) int { return cmp.Compare(a.item.AddedAt, b.item.AddedAt) },
	"track.duration,track.id":      func(a, b *entry) int { return cmp.Compare(a.item.Duration, b.item.Duration) },
	"track.duration:desc,track.id": func(a, b *entry) int { return cmp.Compare(b.item.Duration, a.item.Duration) },
}

// serveListing answers one page of a music library's artists, albums or tracks with the
// listing's total. It answers 400 for another item type. Albums and tracks list in any of the
// sorts that gofi requests. The albums are only those of one genre or one decade where the query
// sets one. Tracks come with their files and have their own album, artist and year, because a
// page of them spans albums.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - key: the music library's key, one the library has.
func (l *library) serveListing(resp http.ResponseWriter, req *http.Request, key string) {
	switch req.URL.Query().Get("type") {
	case artistType:
		sort := req.URL.Query().Get("sort")

		artists, ok := sortArtists(l.artists[key], sort)
		if !ok {
			http.Error(resp, "unknown artist sort", http.StatusBadRequest)

			return
		}

		servePage(resp, req, artists, sort)
	case albumType:
		sort := req.URL.Query().Get("sort")

		albums, ok := sortAlbums(l.albums[key], sort)
		if !ok {
			http.Error(resp, "unknown album sort", http.StatusBadRequest)

			return
		}

		albums, ok = shelved(albums, key, req.URL.Query())
		if !ok {
			http.Error(resp, "decade not a year", http.StatusBadRequest)

			return
		}

		servePage(resp, req, albums, sort)
	case trackType:
		sort := req.URL.Query().Get("sort")

		tracks, ok := sortTracks(l.tracks[key], sort)
		if !ok {
			http.Error(resp, "unknown track sort", http.StatusBadRequest)

			return
		}

		servePage(resp, req, tracks, sort)
	default:
		http.Error(resp, "unknown item type", http.StatusBadRequest)
	}
}

// paging reads a listing's page. Some servers read a page of no items as no limit, which is slow
// on a large library. The fake refuses such a page to keep callers from relying on it.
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
		ParentRatingKey: "", ParentTitle: "", GrandparentTitle: "", GrandparentRatingKey: "", Metadata: itemsOf(page),
		ParentYear: 0, Size: len(page), TotalSize: len(entries),
	})
}

// sortAlbums returns a music library's albums in the order of an album sort. Titles and
// artists compare as their bytes do, so Album 3-10 lists before Album 3-2. Albums that tie keep
// the order they were made in, newest first.
//
// Parameters:
//   - albums: the albums, newest first.
//   - sort: the sort parameter.
//
// Returns:
//   - []*entry: the albums in the sort's order, in a new slice.
//   - bool: whether the sort is one the fake lists albums in.
func sortAlbums(albums []*entry, sort string) ([]*entry, bool) {
	sorted := slices.Clone(albums)

	switch sort {
	case newestFirst:
	case byTitle:
		slices.SortStableFunc(sorted, func(a, b *entry) int { return strings.Compare(a.item.Title, b.item.Title) })
	case byArtistAlbums:
		slices.SortStableFunc(sorted, func(a, b *entry) int {
			return cmp.Or(
				strings.Compare(a.item.ParentTitle, b.item.ParentTitle), strings.Compare(a.item.Title, b.item.Title),
			)
		})
	case oldestFirst:
		slices.SortStableFunc(sorted, func(a, b *entry) int {
			return cmp.Or(cmp.Compare(a.item.Year, b.item.Year), strings.Compare(a.item.Title, b.item.Title))
		})
	case mostPlayed:
		slices.SortStableFunc(sorted, func(a, b *entry) int { return cmp.Compare(b.item.ViewCount, a.item.ViewCount) })
	case shuffled:
		//nolint:gosec // A random album order needs no cryptographic randomness.
		rand.Shuffle(len(sorted), func(i, j int) { sorted[i], sorted[j] = sorted[j], sorted[i] })
	default:
		return nil, false
	}

	return sorted, true
}

// sortTracks returns a music library's tracks in the order of a track sort.
//
// Parameters:
//   - tracks: the tracks, in the default order.
//   - sort: the sort parameter.
//
// Returns:
//   - []*entry: the tracks in the sort's order, in a new slice.
//   - bool: whether the sort is one the fake lists tracks in.
func sortTracks(tracks []*entry, sort string) ([]*entry, bool) {
	if sort == byAlbumArtist {
		return slices.Clone(tracks), true
	}

	compare, ok := trackSorts[sort]
	if !ok {
		return nil, false
	}

	sorted := slices.Clone(tracks)
	slices.SortStableFunc(sorted, compare)

	return sorted, true
}

// sortArtists returns a music library's artists in the order of an artist sort: by title or by
// when the server added each, either way. Titles compare as their bytes do, and ties keep the
// order the artists were made in.
//
// Parameters:
//   - artists: the artists, by title.
//   - sort: the sort parameter.
//
// Returns:
//   - []*entry: the artists in the sort's order, in a new slice.
//   - bool: whether the sort is one the fake lists artists in.
func sortArtists(artists []*entry, sort string) ([]*entry, bool) {
	sorted := slices.Clone(artists)

	switch sort {
	case byTitle:
	case "titleSort:desc":
		slices.SortStableFunc(sorted, func(a, b *entry) int { return strings.Compare(b.item.Title, a.item.Title) })
	case newestFirst:
		slices.SortStableFunc(sorted, func(a, b *entry) int { return cmp.Compare(b.item.AddedAt, a.item.AddedAt) })
	case "addedAt":
		slices.SortStableFunc(sorted, func(a, b *entry) int { return cmp.Compare(a.item.AddedAt, b.item.AddedAt) })
	default:
		return nil, false
	}

	return sorted, true
}
