// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

// fakeTrack is one generated track as the server lists it.
type fakeTrack struct {
	// RatingKey identifies the track.
	RatingKey string `json:"ratingKey"`
	// Title is the track title.
	Title string `json:"title"`
	// GrandparentTitle is the artist.
	GrandparentTitle string `json:"grandparentTitle"`
	// ParentTitle is the album.
	ParentTitle string `json:"parentTitle"`
	// Media holds the track's file.
	Media []fakeMedia `json:"Media"` //nolint:tagliatelle // The Plex wire format capitalizes it.
	// Index is the track number.
	Index int `json:"index"`
	// Duration is the length in milliseconds.
	Duration int `json:"duration"`
	// AddedAt is when the server added the track, in epoch seconds.
	AddedAt int `json:"addedAt"`
}

// fakeMedia is one encoding of a generated track.
type fakeMedia struct {
	// Part holds the file.
	Part []fakePart `json:"Part"` //nolint:tagliatelle // The Plex wire format capitalizes it.
}

// fakePart is the file of a generated track.
type fakePart struct {
	// Key streams the file.
	Key string `json:"key"`
	// Container is the format.
	Container string `json:"container"`
	// Size is the file size.
	Size int `json:"size"`
}

// serveTracks answers one page of a music library's tracks, all on one album. The caller holds
// mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
//   - key: the library's key.
//   - total: the library's track count.
func (f *Fake) serveTracks(resp http.ResponseWriter, req *http.Request, key string, total int) {
	start, size, ok := paging(req)
	if !ok {
		http.Error(resp, "bad paging", http.StatusBadRequest)

		return
	}

	if size == 1 && start == 0 {
		f.counts++
	}

	tracks := make([]fakeTrack, 0, max(min(size, total-start), 0))

	for i := start; i < min(start+size, total); i++ {
		id := key + "-" + strconv.Itoa(i)

		tracks = append(tracks, fakeTrack{
			RatingKey: id, Title: "Track " + id, GrandparentTitle: "Band", ParentTitle: "Album " + key,
			Media: []fakeMedia{{Part: []fakePart{filePart(id)}}}, Index: i + 1, Duration: trackLength,
			AddedAt: trackAdded,
		})
	}

	// Tracks of strings and numbers always encode.
	raw, _ := json.Marshal(tracks)

	reply(resp, fmt.Sprintf(`{"MediaContainer":{"totalSize":%d,"Metadata":%s}}`, total, raw))
}

// filePart returns the file of a generated track.
//
// Parameters:
//   - id: the track's ID.
//
// Returns:
//   - fakePart: the file, which streams from a part key made from id.
func filePart(id string) fakePart {
	return fakePart{Key: "/library/parts/" + id + "/1/file.flac", Container: "flac", Size: trackSize}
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
