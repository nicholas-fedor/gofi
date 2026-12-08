// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"bytes"
	"errors"
	"testing"
)

// maxFuzzBody is the largest response body the fuzz target reads. It is larger than every seed
// and small enough for each run to be fast.
const maxFuzzBody = 1 << 16

// FuzzDecode feeds arbitrary bytes to the response decoder as a listing, as any server can send.
//
// It checks that a failure says the answer is not Jellyfin's, and that the items of a listing it
// decodes give their details without a panic.
//
// The seed corpus has an album listing, a track listing with its streams, a stream whose
// bitrate is at the edge of an int, an empty listing, and bodies that are not listings.
func FuzzDecode(f *testing.F) {
	for _, seed := range []string{
		`{"Items":[{"Name":"Mezzanine","Id":"al3","DateCreated":"2024-05-01T10:00:00.0000000Z",
			"RunTimeTicks":38510000000,"ProductionYear":1998,"Type":"MusicAlbum","Artists":["Massive Attack"],
			"AlbumArtist":"Massive Attack"}],"TotalRecordCount":1,"StartIndex":0}`,
		`{"Items":[{"Name":"Angel","Id":"s1","RunTimeTicks":3790000000,"Type":"Audio","Container":"flac",
			"Genres":["Trip Hop"],"MediaStreams":[{"Type":"Lyric","Codec":"lrc"},
			{"Type":"Audio","Codec":"flac","BitDepth":16,"SampleRate":44100,"BitRate":1010626}]}]}`,
		`{"Items":[{"Id":"s1","MediaStreams":[{"Type":"Audio","BitRate":2000000000}]}]}`,
		`{"Items":[],"TotalRecordCount":0}`,
		`{"Items":null}`,
		`[]`,
		`{"Items":[`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > maxFuzzBody {
			return
		}

		var result itemsResult

		err := decodeResponse(bytes.NewReader(data), "/Items", &result)
		if err != nil {
			if !errors.Is(err, errBadResponse) {
				t.Fatalf("failed without errBadResponse: %v", err)
			}

			return
		}

		for i := range result.Items {
			item := &result.Items[i]

			_, _, _, _ = item.Added(), item.AudioStream(), item.Codec(), item.Genre()
			_, _, _ = item.Kbps(), item.Length(), item.PlaylistLength()
		}
	})
}
